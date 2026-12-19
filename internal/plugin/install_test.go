package plugin

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	appsettings "github.com/signoredellarete/bashes/internal/settings"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalBuildSkipsCatalogAndPluginUpdates(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Any attempted HTTP request would return an error.
	if offers, err := Online(ctx, "local"); err != nil || len(offers) != 0 {
		t.Fatalf("local catalog: %v, %v", offers, err)
	}
	if version, err := UpdateFor(ctx, "org.bashes.editorv2", "0.3.4", "local"); err != nil || version != "" {
		t.Fatalf("local update: %q, %v", version, err)
	}
}

func TestLocalPluginCanBeReinstalledOffline(t *testing.T) {
	dir := t.TempDir()
	data := editorPackage(t, "0.3.5", "", nil)
	stage := filepath.Join(dir, "editor-stage", OfficialEditor)
	// A failed rebuild must not advertise 0.3.6 while the archive is still 0.3.5.
	if err := unpack(editorPackage(t, "0.3.6", "", nil), stage, OfficialEditor); err != nil {
		t.Fatal(err)
	}
	_, archive := assetNames("editor")
	for name, content := range map[string][]byte{"built-plugins": []byte("editor\n"), archive: data} {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0600); err != nil {
			t.Fatal(err)
		}
	}
	r := NewRegistry(t.TempDir(), "linux", "amd64", appsettings.NewRepository(filepath.Join(t.TempDir(), "settings.json")))
	for i := 0; i < 2; i++ {
		offers, err := LocalOffers(dir)
		if err != nil || len(offers) != 1 || offers[0].Version != "0.3.5" {
			t.Fatalf("local catalog: %v, %v", offers, err)
		}
		b, err := offers[0].Download(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if err := r.Install(offers[0], b); err != nil {
			t.Fatal(err)
		}
		if err := r.Uninstall(OfficialEditor); err != nil {
			t.Fatal(err)
		}
	}
}

func editorPackage(t *testing.T, version, extra string, perm []Permission) []byte {
	t.Helper()
	m := Manifest{SchemaVersion: 1, ID: OfficialEditor, Name: "Editor", Version: version, APIVersion: 1, Permissions: perm, Capabilities: []Capability{"remote-editor"}, Executables: map[string]string{"linux/amd64": "editor"}}
	b, _ := json.Marshal(m)
	files := map[string]string{"manifest.json": string(b), "editor": "binary"}
	if extra != "" {
		files[extra] = "bad"
	}
	var out bytes.Buffer
	gz := gzip.NewWriter(&out)
	tw := tar.NewWriter(gz)
	for n, s := range files {
		if err := tw.WriteHeader(&tar.Header{Name: OfficialEditor + "/" + n, Mode: 0700, Size: int64(len(s))}); err != nil {
			t.Fatal(err)
		}
		io.WriteString(tw, s)
	}
	tw.Close()
	gz.Close()
	return out.Bytes()
}
func TestInstallRequiresConsentAndPreservesPreviousVersion(t *testing.T) {
	r := NewRegistry(t.TempDir(), "linux", "amd64", appsettings.NewRepository(filepath.Join(t.TempDir(), "settings.json")))
	install := func(v, p string, perm []Permission) error {
		return r.Install(Offer{ID: OfficialEditor, Version: v}, editorPackage(t, v, p, perm))
	}
	if e := install("1.0.0", "", nil); e != nil {
		t.Fatal(e)
	}
	if _, e := r.EnabledCandidate(OfficialEditor); e == nil {
		t.Fatal("install granted consent")
	}
	if _, e := r.SetEnabled(OfficialEditor, true); e != nil {
		t.Fatal(e)
	}
	if e := install("1.0.1", "../outside", nil); e == nil {
		t.Fatal("accepted traversal")
	}
	if e := install("1.0.1", "", []Permission{PermissionNetworkConnect}); e == nil {
		t.Fatal("new permission silently granted")
	}
	c, e := r.EnabledCandidate(OfficialEditor)
	if e != nil || c.Manifest.Version != "1.0.0" {
		t.Fatalf("lost previous plugin: %v", e)
	}
	if e := install("1.0.1", "", nil); e != nil {
		t.Fatal(e)
	}
	if e := install("1.0.0", "", nil); e == nil {
		t.Fatal("allowed downgrade")
	}
}
func TestDownloadRejectsChecksumMismatch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "bad") }))
	defer srv.Close()
	if _, err := (Offer{url: srv.URL, digest: "invalid"}).Download(context.Background()); err == nil {
		t.Fatal("accepted corrupt download")
	}
}

func TestUninstallManagedPlugin(t *testing.T) {
	root := t.TempDir()
	r := NewRegistry(root, "linux", "amd64", appsettings.NewRepository(filepath.Join(t.TempDir(), "settings.json")))
	if err := r.Install(Offer{ID: OfficialEditor, Version: "1.0.0"}, editorPackage(t, "1.0.0", "", nil)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.SetEnabled(OfficialEditor, true); err != nil {
		t.Fatal(err)
	}
	if err := r.Uninstall(OfficialEditor); err == nil {
		t.Fatal("removed enabled plugin")
	}
	if _, err := r.SetEnabled(OfficialEditor, false); err != nil {
		t.Fatal(err)
	}
	if err := r.Uninstall("../other"); err == nil {
		t.Fatal("accepted arbitrary path")
	}
	if err := r.Uninstall(OfficialEditor); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, OfficialEditor)); !os.IsNotExist(err) {
		t.Fatalf("package still present: %v", err)
	}
}

func TestStableDownloadAuthenticatesPublisher(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	old := releasePublicKey
	defer func() { releasePublicKey = old }()
	releasePublicKey = base64.StdEncoding.EncodeToString(pub)
	data := []byte("plugin")
	sig := ed25519.Sign(priv, data)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/plugin.sig" {
			w.Write(sig)
		} else {
			w.Write(data)
		}
	}))
	defer srv.Close()
	offer := Offer{url: srv.URL + "/plugin", digest: fmt.Sprintf("sha256:%x", sha256.Sum256(data))}
	if _, err := offer.Download(context.Background()); err != nil {
		t.Fatal(err)
	}
	releasePublicKey = base64.StdEncoding.EncodeToString(make([]byte, 32))
	if _, err := offer.Download(context.Background()); err == nil {
		t.Fatal("accepted wrong signer")
	}
}
