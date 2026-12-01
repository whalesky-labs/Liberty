package managed

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type OverlapFile struct {
	TranslationFile
	URL string `json:"url"`
}
type LiveOverlap struct {
	Version          string               `json:"version"`
	SeparatorLicense string               `json:"separatorLicense"`
	DetectorLicense  string               `json:"detectorLicense"`
	EngineVersion    string               `json:"engineVersion"`
	EngineLicense    string               `json:"engineLicense"`
	Files            []OverlapFile        `json:"files"`
	Engines          []TranslationArchive `json:"engines"`
}
type OverlapPaths struct{ Model, Engine string }

func validLiveOverlap(v LiveOverlap) bool {
	if !safeName(v.Version) || v.SeparatorLicense != "Apache-2.0" || v.DetectorLicense != "MIT" || v.EngineVersion != "1.18.1" || v.EngineLicense != "MIT" || len(v.Files) != 5 || len(v.Engines) != 3 {
		return false
	}
	names := map[string]bool{"tdanet_best.py": false, "TDANet-LICENSE": false, "TDANetBest-4ms-LRS2-pytorch_model.bin": false, "segmentation.onnx": false, "segmentation-LICENSE": false}
	for _, f := range v.Files {
		seen, ok := names[f.Path]
		if !ok || seen || !immutableURL(f.URL) || !validHash(f.SHA256) || f.Size < 1 || f.Size > 64*1024*1024 {
			return false
		}
		names[f.Path] = true
	}
	platforms := map[string]bool{}
	for _, a := range v.Engines {
		// ONNX Runtime wheels contain more files than translation wheels. Keep
		// the same path/hash bounds, checking bounded batches of the inventory.
		if len(a.Files) < 1 || len(a.Files) > 512 || platforms[a.Platform] || (a.Platform != "darwin-aarch64" && a.Platform != "darwin-x64" && a.Platform != "windows-x64") {
			return false
		}
		seen := map[string]bool{}
		for _, f := range a.Files {
			if seen[strings.ToLower(f.Path)] {
				return false
			}
			seen[strings.ToLower(f.Path)] = true
			part := a
			part.Files = []TranslationFile{f}
			if !validTranslationArchive(part) {
				return false
			}
		}
		platforms[a.Platform] = true
	}
	return true
}

func (i *Installer) overlapInputs() (LiveOverlap, TranslationArchive, error) {
	if i.Manifest.LiveOverlap == nil || !validLiveOverlap(*i.Manifest.LiveOverlap) {
		return LiveOverlap{}, TranslationArchive{}, ErrManifest
	}
	v := *i.Manifest.LiveOverlap
	for _, a := range v.Engines {
		if a.Platform == i.Platform.ID {
			return v, a, nil
		}
	}
	return v, TranslationArchive{}, ErrManifest
}

func overlapModelInventory(v LiveOverlap) TranslationArchive {
	a := TranslationArchive{SHA256: v.Version}
	for _, f := range v.Files {
		a.Files = append(a.Files, f.TranslationFile)
	}
	return a
}

// Uses the existing exact-inventory verifier under the same mutex/cache as
// translation. No pip invocation, dependency mutation or remote-code discovery.
func (i *Installer) PrepareOverlap(ctx context.Context, progress func(string)) error {
	i.translationMu.Lock()
	defer i.translationMu.Unlock()
	v, engine, err := i.overlapInputs()
	if err != nil {
		return err
	}
	relative := path.Join("runtime", "live-overlap", v.Version, i.Platform.ID)
	root, err := i.runtimeDirectory(relative, true)
	if err != nil {
		return err
	}
	defer root.Close()
	models := overlapModelInventory(v)
	if i.verifyTranslation(ctx, root, "model", models) != nil {
		if err := root.Mkdir("model", 0700); err != nil && !os.IsExist(err) {
			return err
		}
		info, err := root.Lstat("model")
		if err != nil || !info.IsDir() || linkedFile(info) {
			return ErrResources
		}
		modelRoot, err := root.OpenRoot("model")
		if err != nil {
			return err
		}
		defer modelRoot.Close()
		for _, f := range v.Files {
			if progress != nil {
				progress("live_overlap_downloading")
			}
			if err := i.Download.Fetch(ctx, modelRoot, f.Path, f.URL, f.SHA256, &f.Size, nil); err != nil {
				return err
			}
		}
		if err := i.verifyTranslation(ctx, root, "model", models); err != nil {
			return err
		}
	}
	if i.verifyTranslation(ctx, root, "engine", engine) != nil {
		if progress != nil {
			progress("live_overlap_downloading")
		}
		if err := i.Download.Fetch(ctx, root, "engine.zip", engine.URL, engine.SHA256, &engine.Size, nil); err != nil {
			return err
		}
		if err := clearDirectory(root, "stage-engine"); err != nil {
			return err
		}
		if err := Extract(ctx, filepath.Join(i.Root, filepath.FromSlash(relative), "engine.zip"), root, "stage-engine"); err != nil {
			return err
		}
		if err := i.verifyTranslation(ctx, root, "stage-engine", engine); err != nil {
			return err
		}
		if err := clearDirectory(root, "engine"); err != nil {
			return err
		}
		if err := root.Rename("stage-engine", "engine"); err != nil {
			return ErrResources
		}
	}
	return i.verifyTranslation(ctx, root, "engine", engine)
}

func (i *Installer) ResolveOverlap(ctx context.Context) (OverlapPaths, error) {
	i.translationMu.Lock()
	defer i.translationMu.Unlock()
	v, engine, err := i.overlapInputs()
	if err != nil {
		return OverlapPaths{}, err
	}
	relative := path.Join("runtime", "live-overlap", v.Version, i.Platform.ID)
	root, err := i.runtimeDirectory(relative, false)
	if err != nil {
		return OverlapPaths{}, err
	}
	defer root.Close()
	if err := i.verifyTranslation(ctx, root, "model", overlapModelInventory(v)); err != nil {
		return OverlapPaths{}, err
	}
	if err := i.verifyTranslation(ctx, root, "engine", engine); err != nil {
		return OverlapPaths{}, err
	}
	base := filepath.Join(i.Root, filepath.FromSlash(relative))
	return OverlapPaths{Model: filepath.Join(base, "model"), Engine: filepath.Join(base, "engine")}, nil
}
