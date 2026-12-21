package main

import (
	"context"
	"errors"
	"log"
	"os"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"soundcore/internal/q30"
)

// Eventos que recibe el frontend.
const (
	EventState = "headphones:state"
)

// Snapshot es lo que ve la interfaz: conexión + estado de los audífonos.
type Snapshot struct {
	Connected      bool       `json:"connected"`
	Connecting     bool       `json:"connecting"`
	Address        string     `json:"address"`
	Name           string     `json:"name"`
	BatteryPercent int        `json:"batteryPercent"` // de BlueZ, -1 si no se sabe
	State          *q30.State `json:"state"`
	Error          string     `json:"error"`
}

// Catalog son los valores fijos que la interfaz necesita para dibujar controles.
type Catalog struct {
	AppVersion          string       `json:"appVersion"`
	Presets             []q30.Preset `json:"presets"`
	BandHz              []int        `json:"bandHz"`
	CustomPresetID      int          `json:"customPresetId"`
	MinBand             int          `json:"minBand"`
	MaxBand             int          `json:"maxBand"`
	AutoPowerOffMinutes []int        `json:"autoPowerOffMinutes"`
}

func init() {
	application.RegisterEvent[Snapshot](EventState)
}

// HeadphonesService controla la conexión con los Q30.
type HeadphonesService struct {
	mu     sync.Mutex
	dev    *q30.Device
	snap   Snapshot
	cancel context.CancelFunc
	gen    int // sesión actual; descarta eventos de sesiones anteriores
	debug  bool
}

func (h *HeadphonesService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	h.debug = os.Getenv("Q30_DEBUG") != ""
	h.snap.BatteryPercent = -1
	return nil
}

func (h *HeadphonesService) ServiceShutdown() error {
	h.Disconnect()
	return nil
}

// Catalog devuelve presets, bandas y opciones de apagado.
func (h *HeadphonesService) Catalog() Catalog {
	return Catalog{
		AppVersion:          version,
		Presets:             q30.Presets,
		BandHz:              q30.BandHz[:],
		CustomPresetID:      q30.CustomEqualizerID,
		MinBand:             -120,
		MaxBand:             120,
		AutoPowerOffMinutes: q30.AutoPowerOffMinutes,
	}
}

// ListDevices devuelve los dispositivos Bluetooth emparejados.
func (h *HeadphonesService) ListDevices() ([]q30.BluetoothDevice, error) {
	return q30.ListDevices()
}

// Status devuelve el estado actual sin tocar el dispositivo.
func (h *HeadphonesService) Status() Snapshot {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.snap
}

func (h *HeadphonesService) emit() {
	h.mu.Lock()
	s := h.snap
	h.mu.Unlock()
	if app := application.Get(); app != nil {
		app.Event.Emit(EventState, s)
	}
}

func (h *HeadphonesService) setSnap(fn func(*Snapshot)) {
	h.mu.Lock()
	fn(&h.snap)
	h.mu.Unlock()
	h.emit()
}

// Connect abre la sesión de control con los audífonos indicados.
func (h *HeadphonesService) Connect(address, name string) (Snapshot, error) {
	h.Disconnect()
	var gen int
	h.setSnap(func(s *Snapshot) {
		h.gen++
		gen = h.gen
		*s = Snapshot{Connecting: true, Address: address, Name: name, BatteryPercent: -1}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	dev, err := h.dial(ctx, address, gen)
	if err != nil {
		h.setSnap(func(s *Snapshot) { s.Connecting, s.Error = false, err.Error() })
		return h.Status(), err
	}

	watchCtx, stop := context.WithCancel(context.Background())
	h.mu.Lock()
	h.dev, h.cancel = dev, stop
	st := dev.State()
	h.snap.Connecting, h.snap.Connected, h.snap.State, h.snap.Error = false, true, &st, ""
	h.mu.Unlock()
	h.emit()

	go h.watch(watchCtx, dev, address)
	return h.Status(), nil
}

func (h *HeadphonesService) dial(ctx context.Context, address string, gen int) (*q30.Device, error) {
	link, err := q30.Dial(ctx, address)
	if err != nil {
		return nil, err
	}
	onChange := func(st q30.State) {
		h.mu.Lock()
		if h.gen != gen {
			h.mu.Unlock()
			return // evento de una sesión anterior
		}
		h.snap.State = &st
		h.mu.Unlock()
		h.emit()
	}
	return q30.Open(ctx, link, onChange, h.debug)
}

// watch actualiza la batería de BlueZ y detecta la desconexión.
func (h *HeadphonesService) watch(ctx context.Context, dev *q30.Device, address string) {
	updateBattery := func() {
		p := q30.BatteryPercent(address)
		h.mu.Lock()
		changed := h.snap.BatteryPercent != p
		h.snap.BatteryPercent = p
		h.mu.Unlock()
		if changed {
			h.emit()
		}
	}
	updateBattery()
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			updateBattery()
		case <-dev.Done():
			msg := "Se perdió la conexión con los audífonos"
			if err := dev.Err(); err != nil {
				log.Printf("q30: %v", err)
			}
			h.mu.Lock()
			if h.dev == dev {
				h.dev = nil
				h.snap.Connected, h.snap.Error = false, msg
			}
			h.mu.Unlock()
			h.emit()
			return
		}
	}
}

// Disconnect cierra la sesión de control (el audio sigue conectado).
func (h *HeadphonesService) Disconnect() {
	h.mu.Lock()
	dev, cancel := h.dev, h.cancel
	h.dev, h.cancel = nil, nil
	h.gen++
	if dev != nil {
		h.snap.Connected, h.snap.State, h.snap.Error = false, nil, ""
	}
	h.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if dev != nil {
		dev.Close()
		h.emit()
	}
}

var errNotConnected = errors.New("no hay audífonos conectados")

func (h *HeadphonesService) device() (*q30.Device, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.dev == nil {
		return nil, errNotConnected
	}
	return h.dev, nil
}

func opCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 5*time.Second)
}

// Refresh vuelve a pedir el estado completo.
func (h *HeadphonesService) Refresh() error {
	dev, err := h.device()
	if err != nil {
		return err
	}
	ctx, cancel := opCtx()
	defer cancel()
	return dev.RefreshState(ctx)
}

// SetAmbientMode: 0 = cancelación de ruido, 1 = transparencia, 2 = normal.
func (h *HeadphonesService) SetAmbientMode(mode int) error {
	if mode < q30.AmbientNoiseCanceling || mode > q30.AmbientNormal {
		return errors.New("modo inválido")
	}
	return h.setSoundModes(func(m *q30.SoundModes) { m.Ambient = mode })
}

// SetNoiseCancelingMode: 0 = transporte, 1 = exterior, 2 = interior.
func (h *HeadphonesService) SetNoiseCancelingMode(mode int) error {
	if mode < q30.NCTransport || mode > q30.NCIndoor {
		return errors.New("modo de cancelación inválido")
	}
	return h.setSoundModes(func(m *q30.SoundModes) {
		m.NoiseCanceling = mode
		m.Ambient = q30.AmbientNoiseCanceling
	})
}

func (h *HeadphonesService) setSoundModes(fn func(*q30.SoundModes)) error {
	dev, err := h.device()
	if err != nil {
		return err
	}
	m := dev.State().SoundModes
	fn(&m)
	ctx, cancel := opCtx()
	defer cancel()
	return dev.SetSoundModes(ctx, m)
}

// SetEqualizerPreset aplica uno de los perfiles integrados.
func (h *HeadphonesService) SetEqualizerPreset(id int) error {
	p, ok := q30.PresetByID(id)
	if !ok {
		return errors.New("preset desconocido")
	}
	return h.setEqualizer(q30.Equalizer{PresetID: p.ID, Bands: p.Bands})
}

// SetCustomEqualizer aplica 8 bandas en décimas de dB (−120 a 120).
func (h *HeadphonesService) SetCustomEqualizer(bands []int) error {
	if len(bands) != q30.Bands {
		return errors.New("se esperaban 8 bandas")
	}
	e := q30.Equalizer{PresetID: q30.CustomEqualizerID}
	for i, v := range bands {
		e.Bands[i] = max(-120, min(120, v))
	}
	return h.setEqualizer(e)
}

func (h *HeadphonesService) setEqualizer(e q30.Equalizer) error {
	dev, err := h.device()
	if err != nil {
		return err
	}
	ctx, cancel := opCtx()
	defer cancel()
	return dev.SetEqualizer(ctx, e)
}

// SetAutoPowerOff activa o desactiva el apagado automático; index elige la duración.
func (h *HeadphonesService) SetAutoPowerOff(enabled bool, index int) error {
	dev, err := h.device()
	if err != nil {
		return err
	}
	ctx, cancel := opCtx()
	defer cancel()
	return dev.SetAutoPowerOff(ctx, q30.AutoPowerOff{Enabled: enabled, Index: index})
}
