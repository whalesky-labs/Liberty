package managed

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOverlapManifestRejectsMutableUnsafeAndIncompleteInputs(t *testing.T) {
	m, err := LoadManifest()
	if err != nil {
		t.Fatal(err)
	}
	if m.LiveOverlap == nil || !validLiveOverlap(*m.LiveOverlap) {
		t.Fatal("overlap inputs missing")
	}
	for _, mutate := range []func(*LiveOverlap){
		func(v *LiveOverlap) { v.Files[0].Path = "../outside" },
		func(v *LiveOverlap) { v.Files[0].SHA256 = "unverified" },
		func(v *LiveOverlap) { v.Files[0].URL = "http://example.invalid/source" },
		func(v *LiveOverlap) { v.Engines[1].Platform = v.Engines[0].Platform },
		func(v *LiveOverlap) { v.Engines[0].Files[0].Path = "../injected.py" },
		func(v *LiveOverlap) { v.Engines[0].Files[1] = v.Engines[0].Files[0] },
		func(v *LiveOverlap) { v.EngineLicense = "unknown" },
	} {
		copy, err := LoadManifest()
		if err != nil {
			t.Fatal(err)
		}
		mutate(copy.LiveOverlap)
		if validLiveOverlap(*copy.LiveOverlap) {
			t.Fatal("invalid overlap manifest accepted")
		}
	}
}

func TestOverlapResolveChecksModelAndEngineInventoryOnEverySession(t *testing.T) {
	// Inventory tests use synthetic payloads and must also run on Linux CI.
	for _, platform := range []string{"darwin-aarch64", "darwin-x64", "windows-x64"} {
		t.Run(platform, func(t *testing.T) {
			i, err := NewInstaller(t.TempDir(), platform)
			if err != nil {
				t.Fatal(err)
			}
			m := i.Manifest.LiveOverlap
			for n := range m.Files {
				data := []byte("synthetic " + m.Files[n].Path)
				sum := sha256.Sum256(data)
				m.Files[n].Size = int64(len(data))
				m.Files[n].SHA256 = hex.EncodeToString(sum[:])
			}
			for n := range m.Engines {
				sum := sha256.Sum256([]byte("engine"))
				m.Engines[n].Files = []TranslationFile{{Path: "engine.py", Size: 6, SHA256: hex.EncodeToString(sum[:])}}
			}
			base := filepath.Join(i.Root, "runtime", "live-overlap", m.Version, i.Platform.ID)
			for _, name := range []string{"model", "engine"} {
				if err := os.MkdirAll(filepath.Join(base, name), 0700); err != nil {
					t.Fatal(err)
				}
			}
			for _, f := range m.Files {
				if err := os.WriteFile(filepath.Join(base, "model", f.Path), []byte("synthetic "+f.Path), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(base, "engine", "engine.py"), []byte("engine"), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := i.ResolveOverlap(context.Background()); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(base, "model", "extra.py"), []byte("injected"), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := i.ResolveOverlap(context.Background()); err == nil {
				t.Fatal("extra model code accepted")
			}
			if err := os.Remove(filepath.Join(base, "model", "extra.py")); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(base, "model", m.Files[0].Path), []byte("corrupt"), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := i.ResolveOverlap(context.Background()); err == nil {
				t.Fatal("changed model accepted")
			}
		})
	}
}

func TestOverlapInstallDownloadsVerifiesAndReusesExactInventory(t *testing.T) {
	// Inventory tests use synthetic payloads and must also run on Linux CI.
	for _, platform := range []string{"darwin-aarch64", "darwin-x64", "windows-x64"} {
		t.Run(platform, func(t *testing.T) {
			ctx := context.Background()
			i, err := NewInstaller(t.TempDir(), platform)
			if err != nil {
				t.Fatal(err)
			}
			var archive bytes.Buffer
			z := zip.NewWriter(&archive)
			f, err := z.Create("engine.py")
			if err != nil {
				t.Fatal(err)
			}
			if _, err = f.Write([]byte("engine")); err != nil {
				t.Fatal(err)
			}
			if err = z.Close(); err != nil {
				t.Fatal(err)
			}
			payload := map[string][]byte{"engine.zip": archive.Bytes()}
			for _, f := range i.Manifest.LiveOverlap.Files {
				payload[f.Path] = []byte("synthetic " + f.Path)
			}
			requests := 0
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				data, ok := payload[strings.TrimPrefix(r.URL.Path, "/")]
				if !ok {
					http.NotFound(w, r)
					return
				}
				w.Write(data)
			}))
			defer server.Close()
			i.Download = &Downloader{client: server.Client()}
			m := i.Manifest.LiveOverlap
			for n := range m.Files {
				f := &m.Files[n]
				data := payload[f.Path]
				sum := sha256.Sum256(data)
				f.Size = int64(len(data))
				f.SHA256 = hex.EncodeToString(sum[:])
				f.URL = server.URL + "/" + f.Path
			}
			for n := range m.Engines {
				a := &m.Engines[n]
				sum := sha256.Sum256(archive.Bytes())
				a.URL = server.URL + "/engine.zip"
				a.Size = int64(archive.Len())
				a.SHA256 = hex.EncodeToString(sum[:])
				a.Files = []TranslationFile{{Path: "engine.py", Size: 6, SHA256: digest("engine")}}
			}
			if err := i.PrepareOverlap(ctx, nil); err != nil {
				t.Fatal("install failed", err)
			}
			if _, err := i.ResolveOverlap(ctx); err != nil {
				t.Fatal("installed assets not ready", err)
			}
			if err := i.PrepareOverlap(ctx, nil); err != nil {
				t.Fatal(err)
			}
			if requests != 6 {
				t.Fatalf("cache not reused: %d requests", requests)
			}
			paths, err := i.ResolveOverlap(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(paths.Model, m.Files[0].Path), []byte("corrupt"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := i.PrepareOverlap(ctx, nil); err != nil {
				t.Fatal("repair failed", err)
			}
			if _, err := i.ResolveOverlap(ctx); err != nil {
				t.Fatal("repair did not verify", err)
			}
			if requests != 7 {
				t.Fatalf("repair downloaded unrelated assets: %d", requests)
			}
		})
	}
}
