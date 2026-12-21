package main

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"soundcore/internal/updater"
)

// updateRepo es el repositorio de GitHub donde se publican los releases.
// Se puede cambiar al compilar: -ldflags "-X main.updateRepo=usuario/repo"
var updateRepo = "soteiro/soundcore"

const (
	EventUpdate        = "update:state"
	updateCheckDelay   = 8 * time.Second
	updateCheckEvery   = 12 * time.Hour
	updateInstallLimit = 15 * time.Minute
)

// Estados posibles de UpdateState.Status.
const (
	UpdateIdle        = "idle"
	UpdateChecking    = "checking"
	UpdateUpToDate    = "uptodate"
	UpdateAvailable   = "available"
	UpdateDownloading = "downloading"
	UpdateInstalling  = "installing"
	UpdateInstalled   = "installed"
	UpdateError       = "error"
)

// UpdateState es lo que la interfaz muestra sobre las actualizaciones.
type UpdateState struct {
	Status    string  `json:"status"`
	Current   string  `json:"current"`
	Latest    string  `json:"latest"`
	Notes     string  `json:"notes"`
	URL       string  `json:"url"`
	Method    string  `json:"method"` // rpm, local o manual
	Progress  float64 `json:"progress"`
	Error     string  `json:"error"`
	CheckedAt string  `json:"checkedAt"`
	Dev       bool    `json:"dev"` // compilación de desarrollo: no se instala nada
}

func init() {
	application.RegisterEvent[UpdateState](EventUpdate)
}

// UpdateService busca e instala nuevas versiones publicadas en GitHub.
type UpdateService struct {
	headphones *HeadphonesService

	mu      sync.Mutex
	state   UpdateState
	release *updater.Release
	exe     string
	stop    context.CancelFunc
}

func NewUpdateService(h *HeadphonesService) *UpdateService {
	return &UpdateService{headphones: h}
}

func (u *UpdateService) ServiceStartup(context.Context, application.ServiceOptions) error {
	method, exe := updater.Detect()
	u.exe = exe
	u.state = UpdateState{
		Status:  UpdateIdle,
		Current: version,
		Method:  string(method),
		Dev:     !updater.IsRelease(version),
	}
	// Las compilaciones de desarrollo no buscan solas; se puede pedir a mano.
	if u.state.Dev {
		return nil
	}
	ctx, stop := context.WithCancel(context.Background())
	u.stop = stop
	go func() {
		timer := time.NewTimer(updateCheckDelay)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				if _, err := u.Check(); err != nil {
					log.Printf("actualizaciones: %v", err)
				}
				timer.Reset(updateCheckEvery)
			}
		}
	}()
	return nil
}

func (u *UpdateService) ServiceShutdown() error {
	if u.stop != nil {
		u.stop()
	}
	return nil
}

func (u *UpdateService) emit() {
	u.mu.Lock()
	s := u.state
	u.mu.Unlock()
	if app := application.Get(); app != nil {
		app.Event.Emit(EventUpdate, s)
	}
}

func (u *UpdateService) set(fn func(*UpdateState)) {
	u.mu.Lock()
	fn(&u.state)
	u.mu.Unlock()
	u.emit()
}

// State devuelve el estado actual.
func (u *UpdateService) State() UpdateState {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.state
}

func (u *UpdateService) busy() bool {
	switch u.state.Status {
	case UpdateChecking, UpdateDownloading, UpdateInstalling, UpdateInstalled:
		return true
	}
	return false
}

// Check consulta el último release.
func (u *UpdateService) Check() (UpdateState, error) {
	u.mu.Lock()
	if u.busy() {
		s := u.state
		u.mu.Unlock()
		return s, nil
	}
	u.state.Status, u.state.Error = UpdateChecking, ""
	u.mu.Unlock()
	u.emit()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	rel, err := updater.Latest(ctx, updateRepo)
	if err != nil {
		u.set(func(s *UpdateState) { s.Status, s.Error = UpdateError, err.Error() })
		return u.State(), err
	}

	u.mu.Lock()
	u.release = rel
	s := &u.state
	s.Latest, s.Notes, s.URL = rel.Tag, rel.Notes, rel.URL
	s.CheckedAt = time.Now().Format(time.RFC3339)
	if updater.Newer(rel.Tag, version) {
		s.Status = UpdateAvailable
	} else {
		s.Status = UpdateUpToDate
	}
	u.mu.Unlock()
	u.emit()
	return u.State(), nil
}

// Install descarga e instala la versión disponible.
func (u *UpdateService) Install() error {
	u.mu.Lock()
	rel, method, exe := u.release, updater.Method(u.state.Method), u.exe
	if u.state.Status != UpdateAvailable || rel == nil ||
		!updater.Newer(rel.Tag, version) {
		u.mu.Unlock()
		return errors.New("no hay una actualización lista para instalar")
	}
	if method == updater.MethodManual {
		u.mu.Unlock()
		return errors.New("esta copia de la app no se puede actualizar sola; descarga el release desde GitHub")
	}
	u.state.Status, u.state.Progress, u.state.Error = UpdateDownloading, 0, ""
	u.mu.Unlock()
	u.emit()

	err := u.install(rel, method, exe)
	if err != nil {
		// Se vuelve a "disponible" con el error, para poder reintentar.
		u.set(func(s *UpdateState) { s.Status, s.Error, s.Progress = UpdateAvailable, err.Error(), 0 })
		return err
	}
	u.set(func(s *UpdateState) { s.Status, s.Progress = UpdateInstalled, 1 })
	return nil
}

func (u *UpdateService) install(rel *updater.Release, method updater.Method, exe string) error {
	ctx, cancel := context.WithTimeout(context.Background(), updateInstallLimit)
	defer cancel()

	cache, err := os.UserCacheDir()
	if err != nil {
		cache = os.TempDir()
	}
	name := updater.AssetName(method, rel.Tag)
	dst := filepath.Join(cache, updater.PackageName, name)
	defer os.Remove(dst)

	err = updater.Download(ctx, rel, name, dst, func(p float64) {
		u.set(func(s *UpdateState) { s.Progress = p })
	})
	if err != nil {
		return err
	}
	u.set(func(s *UpdateState) { s.Status = UpdateInstalling })

	switch method {
	case updater.MethodRPM:
		return updater.InstallRPM(ctx, dst)
	case updater.MethodLocal:
		return updater.InstallLocal(dst, exe)
	}
	return errors.New("método de instalación no soportado")
}

// Restart cierra la sesión con los audífonos y relanza la app ya actualizada.
func (u *UpdateService) Restart() error {
	u.mu.Lock()
	exe, status := u.exe, u.state.Status
	u.mu.Unlock()
	if status != UpdateInstalled || exe == "" {
		return errors.New("no hay una actualización instalada")
	}
	// Liberar el canal RFCOMM para que la nueva instancia pueda abrirlo.
	u.headphones.Disconnect()
	if err := syscall.Exec(exe, []string{exe}, os.Environ()); err != nil {
		return errors.New("no se pudo reiniciar la app; ciérrala y ábrela de nuevo")
	}
	return nil
}
