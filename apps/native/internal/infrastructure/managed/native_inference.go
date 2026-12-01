package managed

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// NativeInference pins the Intel CPU distribution whose upstream no longer
// publishes wheels. The ordinary managed Python interpreter remains in use.
type NativeInference struct {
	Platform      string                 `json:"platformId"`
	Installer     NativeInferenceAsset   `json:"installer"`
	Packages      []NativeInferenceAsset `json:"packages"`
	Distributions map[string]string      `json:"distributions"`
}

type NativeInferenceAsset struct {
	Name     string `json:"name"`
	Version  string `json:"version"`
	FileName string `json:"fileName"`
	URL      string `json:"url"`
	SHA256   string `json:"sha256"`
	Bytes    int64  `json:"bytes"`
	License  string `json:"license"`
}

func validNativeInference(v NativeInference) bool {
	if v.Platform != "darwin-x64" || v.Installer.Name != "micromamba" || len(v.Packages) < 3 || len(v.Packages) > 160 || len(v.Distributions) != 5 {
		return false
	}
	seen := map[string]bool{}
	for _, a := range append([]NativeInferenceAsset{v.Installer}, v.Packages...) {
		u, err := url.Parse(a.URL)
		if err != nil || !httpsURL(a.URL) || u.Host != "conda.anaconda.org" || !strings.HasPrefix(u.Path, "/conda-forge/") || path.Base(u.Path) != a.FileName || !safeName(a.Name) || !safeName(a.FileName) || !safeName(a.Version) || !validHash(a.SHA256) || a.Bytes <= 0 || a.Bytes > 512*1024*1024 || a.License == "" || seen[a.Name] {
			return false
		}
		seen[a.Name] = true
	}
	for _, name := range []string{"torch", "torchaudio", "torchvision", "torchcodec", "optree"} {
		if !safeName(v.Distributions[name]) {
			return false
		}
	}
	return seen["pytorch"] && seen["torchaudio"] && seen["torchvision"] && seen["torchcodec"] && seen["optree"] && !seen["python"] && !seen["readline"]
}

func (i *Installer) nativeInference() *NativeInference {
	if i.RuntimeProfile != ProductionRuntimeProfile || i.Manifest.NativeInference == nil || i.Platform.ID != i.Manifest.NativeInference.Platform {
		return nil
	}
	return i.Manifest.NativeInference
}

func (i *Installer) installNativeInference(ctx context.Context, generationRoot *os.Root, directory, python string, log func(string) error) error {
	pins := i.nativeInference()
	if pins == nil {
		return nil
	}
	marker, _ := json.Marshal(pins)
	if previous, err := generationRoot.ReadFile("native-inference.json"); err == nil && string(previous) == string(marker) {
		if i.nativeInferenceReady(directory) {
			return nil
		}
	}
	downloads, err := i.downloads()
	if err != nil {
		return err
	}
	defer downloads.Close()
	for _, a := range append([]NativeInferenceAsset{pins.Installer}, pins.Packages...) {
		if err := i.Download.Fetch(ctx, downloads, a.FileName, a.URL, a.SHA256, &a.Bytes, nil); err != nil {
			return err
		}
	}
	if err := clearDirectory(generationRoot, "native-installer"); err != nil {
		return err
	}
	if err := Extract(ctx, filepath.Join(i.PlatformRoot(), "downloads", pins.Installer.FileName), generationRoot, "native-installer"); err != nil {
		return err
	}
	installer := filepath.Join(directory, "native-installer", "bin", "micromamba")
	if _, err := resolvedArtifact(i.PlatformRoot(), installer, false); err != nil {
		return ErrResources
	}
	if err := clearDirectory(generationRoot, "native-torch"); err != nil {
		return err
	}
	if err := clearDirectory(generationRoot, "native-package-cache"); err != nil {
		return err
	}
	var spec strings.Builder
	spec.WriteString("@EXPLICIT\n")
	for _, a := range pins.Packages {
		fileURL := url.URL{Scheme: "file", Path: filepath.Join(i.PlatformRoot(), "downloads", a.FileName)}
		spec.WriteString(fileURL.String() + "#" + a.SHA256 + "\n")
	}
	if err := generationRoot.WriteFile("native-inference-explicit.txt", []byte(spec.String()), 0600); err != nil {
		return ErrResources
	}
	args := []string{"--no-rc", "--no-env", "create", "--offline", "--always-copy", "--no-pyc", "--no-allow-softlinks", "--safety-checks", "enabled", "--extra-safety-checks", "--root-prefix", filepath.Join(directory, "native-package-cache"), "--prefix", filepath.Join(directory, "native-torch"), "--platform", "osx-64", "--file", filepath.Join(directory, "native-inference-explicit.txt"), "--yes", "--quiet"}
	runCtx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	if err := i.runCommand(runCtx, installer, args, directory, log); err != nil {
		return err
	}
	if err := i.verifyNativeInference(directory); err != nil {
		return err
	}
	if err := preserveNativeLicenses(filepath.Join(directory, "native-package-cache", "pkgs"), generationRoot, pins.Packages); err != nil {
		return err
	}
	// Python -I still reads site .pth files. A relative path adds the verified
	// native distribution without executable startup code or global variables.
	site := filepath.Join(filepath.Dir(filepath.Dir(python)), "lib", "python3.11", "site-packages")
	relative, err := filepath.Rel(site, filepath.Join(directory, "native-torch", "lib", "python3.11", "site-packages"))
	if err != nil {
		return ErrResources
	}
	bridge, err := filepath.Rel(directory, filepath.Join(site, "liberty_native_inference.pth"))
	if err != nil {
		return ErrResources
	}
	if err := generationRoot.WriteFile(filepath.ToSlash(bridge), []byte(relative+"\n"), 0600); err != nil {
		return ErrResources
	}
	if err := generationRoot.WriteFile("native-inference.json", marker, 0600); err != nil {
		return ErrResources
	}
	// Copies in the final prefix do not depend on the package cache.
	return clearDirectory(generationRoot, "native-package-cache")
}

func (i *Installer) nativeInferenceReady(directory string) bool {
	if i.nativeInference() == nil {
		return true
	}
	notices, err := os.ReadFile(filepath.Join(directory, "native-inference-NOTICES.txt"))
	if err != nil || string(notices) != resources["native-inference-NOTICES.txt"] {
		return false
	}
	return i.verifyNativeInference(directory) == nil
}

func preserveNativeLicenses(cache string, root *os.Root, packages []NativeInferenceAsset) error {
	for _, p := range packages {
		stem := strings.TrimSuffix(strings.TrimSuffix(p.FileName, ".conda"), ".tar.bz2")
		dir := filepath.Join(cache, stem, "info", "licenses")
		info, err := os.Stat(dir)
		if os.IsNotExist(err) {
			continue
		} // Some metadata-only packages have no payload license file.
		if err != nil || !info.IsDir() {
			return ErrResources
		}
		err = filepath.WalkDir(dir, func(name string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			rel, err := filepath.Rel(dir, name)
			if err != nil {
				return ErrResources
			}
			if rel == "." {
				return nil
			}
			if _, err := safeRelative(filepath.ToSlash(rel)); err != nil {
				return ErrResources
			}
			if entry.IsDir() {
				return nil
			}
			if !entry.Type().IsRegular() {
				return ErrResources
			}
			data, err := os.ReadFile(name)
			if err != nil || len(data) > 4*1024*1024 {
				return ErrResources
			}
			target := path.Join("native-licenses", p.Name, filepath.ToSlash(rel))
			if err := root.MkdirAll(path.Dir(target), 0700); err != nil {
				return ErrResources
			}
			return root.WriteFile(target, data, 0600)
		})
		if err != nil {
			return ErrResources
		}
	}
	return root.WriteFile("native-inference-NOTICES.txt", []byte(resources["native-inference-NOTICES.txt"]), 0600)
}

func (i *Installer) verifyNativeInference(directory string) error {
	pins := i.nativeInference()
	if pins == nil {
		return nil
	}
	nativePath := filepath.Join(directory, "native-torch")
	root, err := os.OpenRoot(nativePath)
	if err != nil {
		return ErrResources
	}
	defer root.Close()
	metadata, err := fs.ReadDir(root.FS(), "conda-meta")
	if err != nil {
		return ErrResources
	}
	expected := map[string]NativeInferenceAsset{}
	for _, p := range pins.Packages {
		expected[strings.TrimSuffix(strings.TrimSuffix(p.FileName, ".conda"), ".tar.bz2")+".json"] = p
	}
	count := 0
	for _, entry := range metadata {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		pin, ok := expected[entry.Name()]
		if !ok || entry.IsDir() {
			return ErrResources
		}
		data, err := root.ReadFile("conda-meta/" + entry.Name())
		if err != nil {
			return ErrResources
		}
		var record struct {
			Name     string `json:"name"`
			Version  string `json:"version"`
			Filename string `json:"fn"`
			Paths    struct {
				Paths []struct {
					Path     string `json:"_path"`
					Type     string `json:"path_type"`
					Hash     string `json:"sha256_in_prefix"`
					Original string `json:"sha256"`
				} `json:"paths"`
			} `json:"paths_data"`
		}
		if json.Unmarshal(data, &record) != nil || record.Name != pin.Name || record.Version != pin.Version || record.Filename != pin.FileName {
			return ErrResources
		}
		for _, file := range record.Paths.Paths {
			if _, err := safeRelative(file.Path); err != nil {
				return ErrResources
			}
			// Interpreter bytecode embeds runtime-specific paths and is refreshed
			// on import. Require its hashed source instead of comparing a cache.
			if strings.HasSuffix(file.Path, ".pyc") && strings.Contains(file.Path, "/__pycache__/") {
				base := strings.SplitN(path.Base(file.Path), ".cpython-", 2)
				if len(base) != 2 {
					return ErrResources
				}
				source := path.Join(path.Dir(path.Dir(file.Path)), base[0]+".py")
				found := false
				for _, candidate := range record.Paths.Paths {
					if candidate.Path == source && validHash(candidate.Original) {
						found = true
						break
					}
				}
				if !found {
					return ErrResources
				}
				continue
			}
			info, err := root.Lstat(file.Path)
			if err != nil {
				return ErrResources
			}
			if info.Mode()&os.ModeSymlink != 0 {
				resolved, err := filepath.EvalSymlinks(filepath.Join(nativePath, filepath.FromSlash(file.Path)))
				if err != nil || !withinDirectory(nativePath, resolved) {
					return ErrResources
				}
				continue
			}
			if info.IsDir() {
				continue
			}
			hash := file.Hash
			if hash == "" {
				hash = file.Original
			}
			if !validHash(hash) || !checksum(root, file.Path, hash, nil) {
				return ErrResources
			}
		}
		count++
	}
	if count != len(expected) {
		return ErrResources
	}
	return nil
}
