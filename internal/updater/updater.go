// Package updater busca nuevas versiones en los releases de GitHub y las instala.
//
// Según cómo se instaló la app, la actualización se aplica de distinta forma:
//   - MethodRPM: paquete del sistema; se descarga el .rpm y se instala con
//     `pkexec dnf install`, que pide la contraseña con el diálogo del escritorio.
//   - MethodLocal: instalación de usuario (~/.local/bin); se reemplaza el binario
//     sin permisos de administrador.
//   - MethodManual: cualquier otro caso (p. ej. una compilación de desarrollo);
//     solo se ofrece abrir la página del release.
package updater

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// PackageName es el nombre del paquete RPM y del binario instalado.
const PackageName = "soundcore-q30"

const (
	userAgent    = "soundcore-q30-updater"
	maxAssetSize = 200 << 20 // 200 MiB
)

// ErrNoReleases indica que el repositorio aún no tiene releases publicados.
var ErrNoReleases = errors.New("el repositorio todavía no tiene releases")

var httpClient = &http.Client{Timeout: 5 * time.Minute}

// Asset es un archivo adjunto a un release.
type Asset struct {
	Name string
	URL  string
	Size int64
}

// Release es un release publicado en GitHub.
type Release struct {
	Tag         string
	Notes       string
	URL         string
	PublishedAt time.Time
	Assets      []Asset
}

// Asset busca un adjunto por nombre.
func (r *Release) Asset(name string) (Asset, bool) {
	for _, a := range r.Assets {
		if a.Name == name {
			return a, true
		}
	}
	return Asset{}, false
}

// Latest obtiene el último release estable de owner/repo.
func Latest(ctx context.Context, repo string) (*Release, error) {
	url := "https://api.github.com/repos/" + repo + "/releases/latest"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", userAgent)
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("no se pudo consultar GitHub: %w", err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, ErrNoReleases
	case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests:
		return nil, errors.New("GitHub limitó las consultas; intenta más tarde")
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("GitHub respondió %s", resp.Status)
	}

	var body struct {
		TagName     string    `json:"tag_name"`
		Body        string    `json:"body"`
		HTMLURL     string    `json:"html_url"`
		PublishedAt time.Time `json:"published_at"`
		Assets      []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
			Size               int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&body); err != nil {
		return nil, fmt.Errorf("respuesta inválida de GitHub: %w", err)
	}
	r := &Release{Tag: body.TagName, Notes: body.Body, URL: body.HTMLURL, PublishedAt: body.PublishedAt}
	for _, a := range body.Assets {
		r.Assets = append(r.Assets, Asset{Name: a.Name, URL: a.BrowserDownloadURL, Size: a.Size})
	}
	return r, nil
}

// parseVersion interpreta "v1.2.3" o "1.2.3" (ignora sufijos como "-rc1").
func parseVersion(v string) ([3]int, bool) {
	var out [3]int
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// IsRelease indica si la versión es de un release (y no "dev").
func IsRelease(v string) bool {
	_, ok := parseVersion(v)
	return ok
}

// Newer indica si latest es posterior a current. Si alguna no es una versión
// válida, devuelve false.
func Newer(latest, current string) bool {
	l, ok1 := parseVersion(latest)
	c, ok2 := parseVersion(current)
	if !ok1 || !ok2 {
		return false
	}
	for i := range l {
		if l[i] != c[i] {
			return l[i] > c[i]
		}
	}
	return false
}

// Method es la forma de aplicar una actualización.
type Method string

const (
	MethodRPM    Method = "rpm"
	MethodLocal  Method = "local"
	MethodManual Method = "manual"
)

// Detect averigua cómo está instalada la app que se está ejecutando.
func Detect() (Method, string) {
	exe, err := os.Executable()
	if err != nil {
		return MethodManual, ""
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	if runtime.GOARCH != "amd64" {
		return MethodManual, exe
	}
	if out, err := exec.Command("rpm", "-qf", "--qf", "%{NAME}", exe).Output(); err == nil &&
		strings.TrimSpace(string(out)) == PackageName {
		return MethodRPM, exe
	}
	if filepath.Base(exe) == PackageName && unix.Access(filepath.Dir(exe), unix.W_OK) == nil {
		return MethodLocal, exe
	}
	return MethodManual, exe
}

// AssetName es el adjunto del release que corresponde a cada método.
func AssetName(m Method, tag string) string {
	switch m {
	case MethodRPM:
		return fmt.Sprintf("%s-%s-x86_64.rpm", PackageName, tag)
	case MethodLocal:
		return fmt.Sprintf("%s-%s-linux-amd64.tar.gz", PackageName, tag)
	}
	return ""
}

// Download baja un adjunto a dst y comprueba su SHA-256 contra el archivo
// "<nombre>.sha256" del mismo release.
func Download(ctx context.Context, r *Release, name, dst string, progress func(float64)) error {
	asset, ok := r.Asset(name)
	if !ok {
		return fmt.Errorf("el release %s no incluye %s", r.Tag, name)
	}
	sumAsset, ok := r.Asset(name + ".sha256")
	if !ok {
		return fmt.Errorf("el release %s no incluye la suma de verificación de %s", r.Tag, name)
	}
	var sumBuf strings.Builder
	if err := fetch(ctx, sumAsset.URL, &sumBuf, 4096, nil); err != nil {
		return err
	}
	fields := strings.Fields(sumBuf.String())
	if len(fields) == 0 {
		return errors.New("archivo de suma de verificación vacío")
	}
	want := strings.ToLower(fields[0])

	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	h := sha256.New()
	err = fetch(ctx, asset.URL, io.MultiWriter(f, h), maxAssetSize, func(done, total int64) {
		if progress != nil && total > 0 {
			progress(float64(done) / float64(total))
		}
	})
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(dst)
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		os.Remove(dst)
		return fmt.Errorf("la descarga de %s está dañada (la suma SHA-256 no coincide)", name)
	}
	return nil
}

func fetch(ctx context.Context, url string, w io.Writer, limit int64, progress func(done, total int64)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("error de descarga: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("error de descarga: %s", resp.Status)
	}
	if resp.ContentLength > limit {
		return errors.New("el archivo es demasiado grande")
	}
	pr := &progressReader{r: io.LimitReader(resp.Body, limit+1), total: resp.ContentLength, fn: progress}
	n, err := io.Copy(w, pr)
	if err != nil {
		return fmt.Errorf("error de descarga: %w", err)
	}
	if n > limit {
		return errors.New("el archivo es demasiado grande")
	}
	return nil
}

type progressReader struct {
	r     io.Reader
	done  int64
	total int64
	last  time.Time
	fn    func(done, total int64)
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.done += int64(n)
	if p.fn != nil && (time.Since(p.last) > 150*time.Millisecond || err == io.EOF) {
		p.last = time.Now()
		p.fn(p.done, p.total)
	}
	return n, err
}

// InstallRPM instala (o actualiza) el paquete con dnf, pidiendo autorización
// mediante polkit.
func InstallRPM(ctx context.Context, rpmPath string) error {
	pkexec, err := exec.LookPath("pkexec")
	if err != nil {
		return errors.New("no se encontró pkexec (paquete polkit)")
	}
	dnf, err := exec.LookPath("dnf")
	if err != nil {
		return errors.New("no se encontró dnf")
	}
	out, err := exec.CommandContext(ctx, pkexec, dnf, "install", "-y", rpmPath).CombinedOutput()
	if err == nil {
		return nil
	}
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		switch exitErr.ExitCode() {
		case 126:
			return errors.New("instalación cancelada: no se otorgó la autorización")
		case 127:
			return errors.New("no se pudo obtener la autorización de administrador")
		}
	}
	return fmt.Errorf("dnf no pudo instalar la actualización: %s", lastLines(string(out), 3))
}

// InstallLocal reemplaza el binario exe por el contenido en el tarball del
// release. El reemplazo es atómico (rename en el mismo directorio).
func InstallLocal(tarPath, exe string) error {
	f, err := os.Open(tarPath)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("paquete inválido: %w", err)
	}
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return errors.New("el paquete no contiene bin/soundcore")
		}
		if err != nil {
			return fmt.Errorf("paquete inválido: %w", err)
		}
		if hdr.Typeflag != tar.TypeReg || !strings.HasSuffix(hdr.Name, "/bin/soundcore") {
			continue
		}
		tmp := exe + ".new"
		out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			return fmt.Errorf("no se pudo escribir en %s: %w", filepath.Dir(exe), err)
		}
		_, err = io.Copy(out, io.LimitReader(tr, maxAssetSize))
		if err == nil {
			err = out.Sync()
		}
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err == nil {
			err = os.Rename(tmp, exe)
		}
		if err != nil {
			os.Remove(tmp)
			return fmt.Errorf("no se pudo reemplazar el ejecutable: %w", err)
		}
		return nil
	}
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, " · ")
}
