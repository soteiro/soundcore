package updater

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		latest, current string
		want            bool
	}{
		{"v0.2.0", "v0.1.0", true},
		{"v0.1.1", "v0.1.0", true},
		{"v1.0.0", "v0.9.9", true},
		{"v0.10.0", "v0.9.0", true},
		{"v0.1.0", "v0.1.0", false},
		{"v0.1.0", "v0.2.0", false},
		{"v0.2.0", "dev", false},
		{"basura", "v0.1.0", false},
		{"0.2.0", "v0.1.0-rc1", true},
	}
	for _, c := range cases {
		if got := Newer(c.latest, c.current); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, se esperaba %v", c.latest, c.current, got, c.want)
		}
	}
}

func TestAssetName(t *testing.T) {
	if got := AssetName(MethodRPM, "v0.2.0"); got != "soundcore-q30-v0.2.0-x86_64.rpm" {
		t.Errorf("rpm: %s", got)
	}
	if got := AssetName(MethodLocal, "v0.2.0"); got != "soundcore-q30-v0.2.0-linux-amd64.tar.gz" {
		t.Errorf("local: %s", got)
	}
	if got := AssetName(MethodManual, "v0.2.0"); got != "" {
		t.Errorf("manual: %s", got)
	}
}

func makeTarball(t *testing.T, binary []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	add := func(name string, data []byte) {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(data)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		tw.Write(data)
	}
	add("soundcore-q30-v0.2.0-linux-amd64/README.md", []byte("hola"))
	add("soundcore-q30-v0.2.0-linux-amd64/bin/soundcore", binary)
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func TestDownloadAndInstallLocal(t *testing.T) {
	newBinary := []byte("#!/bin/sh\necho nueva\n")
	tarball := makeTarball(t, newBinary)
	sum := sha256.Sum256(tarball)
	name := AssetName(MethodLocal, "v0.2.0")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + name:
			w.Write(tarball)
		case "/" + name + ".sha256":
			fmt.Fprintf(w, "%s  %s\n", hex.EncodeToString(sum[:]), name)
		case "/malo.sha256":
			fmt.Fprintf(w, "%064x  malo\n", 0)
		case "/malo":
			w.Write(tarball)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	rel := &Release{Tag: "v0.2.0", Assets: []Asset{
		{Name: name, URL: srv.URL + "/" + name},
		{Name: name + ".sha256", URL: srv.URL + "/" + name + ".sha256"},
		{Name: "malo", URL: srv.URL + "/malo"},
		{Name: "malo.sha256", URL: srv.URL + "/malo.sha256"},
	}}
	dir := t.TempDir()

	// Una suma incorrecta debe rechazarse y no dejar el archivo.
	bad := filepath.Join(dir, "malo")
	if err := Download(context.Background(), rel, "malo", bad, nil); err == nil {
		t.Fatal("se esperaba error de suma de verificación")
	}
	if _, err := os.Stat(bad); !os.IsNotExist(err) {
		t.Fatal("la descarga dañada no se eliminó")
	}

	dst := filepath.Join(dir, name)
	var last float64
	if err := Download(context.Background(), rel, name, dst, func(p float64) { last = p }); err != nil {
		t.Fatal(err)
	}
	if last != 1 {
		t.Errorf("progreso final = %v", last)
	}

	exe := filepath.Join(dir, "soundcore-q30")
	os.WriteFile(exe, []byte("vieja"), 0o755)
	if err := InstallLocal(dst, exe); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(exe)
	if !bytes.Equal(got, newBinary) {
		t.Errorf("binario instalado = %q", got)
	}
	if st, _ := os.Stat(exe); st.Mode().Perm()&0o100 == 0 {
		t.Error("el binario no quedó ejecutable")
	}
}
