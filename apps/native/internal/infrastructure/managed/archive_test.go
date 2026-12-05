package managed

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func TestBzipArchiveSharesTraversalAndIntegrityChecks(t *testing.T) {
	for _, tc := range []struct {
		encoded string
		valid   bool
	}{
		{"QlpoOTFBWSZTWfRiB3QAAG97gMmAAAFAAP6AEAB6I54ACAggAFRGqP1Q0DRtQ0zSZBJRqAGgGmIH2149CDypCEZd12mmDWIEOBxSDJNu8RwwRT12pxEWW7xicKeyyiWpWqWtyAET8XckU4UJD0Ygd0A=", true},
		{"QlpoOTFBWSZTWTzGM3MAAFt7gMmAAAFAAd2AAIBqAF4ACAggAFQ0o9EYmRmjU9ARUTQNGgAN/zMiiHskRNfLbzadlyCQCBlQpJZbxEQyHKOqj38Basymw/GehrUiIgNi7kinChIHmMZuYA==", false},
	} {
		data, err := base64.StdEncoding.DecodeString(tc.encoded)
		if err != nil {
			t.Fatal(err)
		}
		for _, truncated := range []bool{false, true} {
			dir := t.TempDir()
			archive := filepath.Join(t.TempDir(), "synthetic.tar.bz2")
			payload := data
			if truncated {
				payload = data[:len(data)-8]
			}
			if os.WriteFile(archive, payload, 0600) != nil {
				t.Fatal("fixture")
			}
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			err = Extract(context.Background(), archive, root, "stage")
			root.Close()
			if tc.valid && !truncated {
				b, e := os.ReadFile(filepath.Join(dir, "stage/bin/micromamba"))
				if err != nil || e != nil || string(b) != "test" {
					t.Fatal("valid bzip archive failed", err, e)
				}
			} else if err == nil {
				t.Fatal("invalid bzip archive accepted")
			}
		}
	}
}

func zipFixture(t *testing.T, entries map[string]string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "fixture.zip")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for name, data := range entries {
		out, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := out.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if w.Close() != nil || f.Close() != nil {
		t.Fatal("archive close")
	}
	return p
}
func tarFixture(t *testing.T, headers []*tar.Header) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "fixture.tar.gz")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	w := tar.NewWriter(gz)
	for _, h := range headers {
		if w.WriteHeader(h) != nil {
			t.Fatal("tar header")
		}
		if h.Size > 0 {
			if _, err := w.Write(bytes.Repeat([]byte("x"), int(h.Size))); err != nil {
				t.Fatal(err)
			}
		}
	}
	if w.Close() != nil || gz.Close() != nil || f.Close() != nil {
		t.Fatal("tar close")
	}
	return p
}
func TestArchivePreflightRejectsEscapesAndAliasesBeforeWrites(t *testing.T) {
	for _, name := range []string{"../escape", "/absolute", "C:/absolute", "dir\\file", "NUL.txt", "dir/COM1", "dir/name. ", "dir/../../escape"} {
		t.Run(name, func(t *testing.T) {
			archive := zipFixture(t, map[string]string{"valid.txt": "valid", name: "escape"})
			dir := t.TempDir()
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			if Extract(context.Background(), archive, root, "stage") == nil {
				t.Fatal("unsafe archive accepted")
			}
			entries, _ := os.ReadDir(dir)
			if len(entries) != 0 {
				t.Fatal("preflight wrote output")
			}
		})
	}
	archive := zipFixture(t, map[string]string{"A/file": "one", "a/FILE": "two"})
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if Extract(context.Background(), archive, root, "stage") == nil {
		t.Fatal("case aliases accepted")
	}
}
func TestArchiveExtractsSafePythonLinksAndPreservesExistingDestination(t *testing.T) {
	archive := tarFixture(t, []*tar.Header{
		{Name: "python/bin/python3.10", Mode: 0755, Size: 7, Typeflag: tar.TypeReg},
		{Name: "python/bin/python3", Linkname: "python3.10", Typeflag: tar.TypeSymlink},
		{Name: "python/bin/python", Linkname: "python/bin/python3.10", Typeflag: tar.TypeLink},
	})
	directory := t.TempDir()
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := Extract(context.Background(), archive, root, "stage"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"python", "python3", "python3.10"} {
		data, err := os.ReadFile(filepath.Join(directory, "stage", "python", "bin", name))
		if err != nil || string(data) != "xxxxxxx" {
			t.Fatal("Python link layout changed")
		}
	}
	if Extract(context.Background(), archive, root, "stage") == nil {
		t.Fatal("existing stage overwritten")
	}
}
func TestArchiveRejectsEscapingLinksParentsAndTruncatedGzip(t *testing.T) {
	fixtures := [][]*tar.Header{
		{{Name: "dir/link", Linkname: "../../outside", Typeflag: tar.TypeSymlink}},
		{{Name: "link", Linkname: "inside", Typeflag: tar.TypeSymlink}, {Name: "link/file", Size: 1, Typeflag: tar.TypeReg}},
		{{Name: "a", Linkname: "b", Typeflag: tar.TypeSymlink}, {Name: "b", Linkname: "a", Typeflag: tar.TypeSymlink}},
		{{Name: "pipe", Typeflag: tar.TypeFifo}},
	}
	for _, headers := range fixtures {
		root, err := os.OpenRoot(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		if Extract(context.Background(), tarFixture(t, headers), root, "stage") == nil {
			t.Fatal("unsafe tar accepted")
		}
		root.Close()
	}
	archive := tarFixture(t, []*tar.Header{{Name: "valid", Size: 3, Mode: 0600, Typeflag: tar.TypeReg}})
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	if os.WriteFile(archive, data[:len(data)-6], 0600) != nil {
		t.Fatal("truncate")
	}
	directory := t.TempDir()
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if Extract(context.Background(), archive, root, "stage") == nil {
		t.Fatal("truncated gzip accepted")
	}
	if _, err := root.Stat("stage"); !os.IsNotExist(err) {
		t.Fatal("invalid gzip left output")
	}
}
func TestArchiveRejectsComponentLinkEscapesBeforeCreatingStage(t *testing.T) {
	for _, kind := range []byte{tar.TypeSymlink, tar.TypeLink} {
		for _, link := range []string{"dir/up/../../outside", "loop/file", "file/../target", "missing-hard"} {
			t.Run(string(kind)+"/"+link, func(t *testing.T) {
				headers := []*tar.Header{
					{Name: "dir", Typeflag: tar.TypeDir},
					{Name: "dir/up", Linkname: "../dir", Typeflag: tar.TypeSymlink},
					{Name: "loop", Linkname: "loop/child", Typeflag: tar.TypeSymlink},
					{Name: "file", Size: 1, Typeflag: tar.TypeReg},
					{Name: "probe", Linkname: link, Typeflag: kind},
				}
				// Use only the links needed by each case so another invalid
				// entry cannot hide a regression in the path under test.
				switch link {
				case "dir/up/../../outside":
					headers = append(headers[:2], headers[4])
				case "loop/file":
					headers = []*tar.Header{headers[2], headers[4]}
				case "file/../target":
					headers = headers[3:]
				case "missing-hard":
					if kind == tar.TypeSymlink {
						return // dangling internal symlinks remain supported
					}
					headers = headers[4:]
				}
				directory := t.TempDir()
				root, err := os.OpenRoot(directory)
				if err != nil {
					t.Fatal(err)
				}
				defer root.Close()
				archive := tarFixture(t, headers)
				if Extract(context.Background(), archive, root, "stage") == nil {
					t.Fatal("unsafe link accepted")
				}
				if _, err := root.Stat("stage"); !os.IsNotExist(err) {
					t.Fatal("unsafe link left output")
				}
				plan := archivePlan{}
				for _, header := range headers {
					entryKind, _ := tarKind(header)
					if err := plan.add(archiveEntry{name: header.Name, link: header.Linkname, kind: entryKind, size: header.Size}); err != nil {
						t.Fatal(err)
					}
				}
				if plan.validateLinks() == nil {
					t.Fatal("unsafe link passed preflight")
				}
			})
		}
	}
}

func TestArchiveComponentResolutionMatchesPublishedLinks(t *testing.T) {
	archive := tarFixture(t, []*tar.Header{
		{Name: "real/sub", Typeflag: tar.TypeDir},
		{Name: "real/data", Size: 7, Mode: 0600, Typeflag: tar.TypeReg},
		{Name: "data", Size: 2, Mode: 0600, Typeflag: tar.TypeReg},
		{Name: "alias", Linkname: "real/sub", Typeflag: tar.TypeSymlink},
		{Name: "symbolic", Linkname: "alias/../data", Typeflag: tar.TypeSymlink},
		{Name: "hard-chain", Linkname: "hard", Typeflag: tar.TypeLink},
		{Name: "hard", Linkname: "alias/../data", Typeflag: tar.TypeLink},
		{Name: "dangling", Linkname: "real/missing", Typeflag: tar.TypeSymlink},
	})
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := Extract(context.Background(), archive, root, "stage"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"symbolic", "hard", "hard-chain"} {
		data, err := root.ReadFile("stage/" + name)
		if err != nil || string(data) != "xxxxxxx" {
			t.Fatal("link used lexical cleaning rather than component resolution", name, err)
		}
	}
	link, err := root.Readlink("stage/symbolic")
	if err != nil || link != "alias/../data" {
		t.Fatal("symlink payload changed")
	}
	if _, err := root.Lstat("stage/dangling"); err != nil {
		t.Fatal("safe dangling link was lost")
	}
}

func TestArchiveCancellationLeavesNoPartialOutput(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if Extract(ctx, zipFixture(t, map[string]string{"file": "data"}), root, "stage") != context.Canceled {
		t.Fatal("cancellation lost")
	}
	if _, err := root.Stat("stage"); !os.IsNotExist(err) {
		t.Fatal("cancelled extraction published stage")
	}
}
