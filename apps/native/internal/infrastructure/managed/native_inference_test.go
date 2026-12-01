package managed

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestNativeInferencePinsRejectMutableOrForeignAssets(t *testing.T) {
	m, err := LoadManifest()
	if err != nil || m.NativeInference == nil {
		t.Fatal("native inference pins unavailable", err)
	}
	for _, change := range []func(*NativeInference){
		func(v *NativeInference) { v.Platform = "windows-x64" },
		func(v *NativeInference) { v.Packages[0].URL = "https://example.test/unknown" },
		func(v *NativeInference) { v.Packages[0].SHA256 = "invalid" },
		func(v *NativeInference) { v.Packages[0].FileName = "../escape" },
		func(v *NativeInference) { v.Packages[0].Name = "python" },
		func(v *NativeInference) { v.Packages = append(v.Packages, v.Packages[0]) },
		func(v *NativeInference) { delete(v.Distributions, "torch") },
	} {
		b, _ := json.Marshal(m.NativeInference)
		var v NativeInference
		_ = json.Unmarshal(b, &v)
		change(&v)
		if validNativeInference(v) {
			t.Fatal("unsafe native inference manifest accepted")
		}
	}
}

func TestNativeInferenceVerifiesPackageFilesAndConfinedLinks(t *testing.T) {
	m, err := LoadManifest()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	native := filepath.Join(dir, "native-torch")
	if os.MkdirAll(filepath.Join(native, "conda-meta"), 0700) != nil {
		t.Fatal("fixture")
	}
	data := []byte("synthetic-library")
	pin := NativeInferenceAsset{Name: "pytorch", Version: "2.14.1", FileName: "pytorch.conda"}
	i := &Installer{RuntimeProfile: ProductionRuntimeProfile, Platform: Platform{ID: "darwin-x64"}, Manifest: m}
	i.Manifest.NativeInference = &NativeInference{Platform: "darwin-x64", Packages: []NativeInferenceAsset{pin}}
	if os.WriteFile(filepath.Join(native, "library"), data, 0600) != nil {
		t.Fatal("fixture")
	}
	digest := sha256.Sum256(data)
	hash := hex.EncodeToString(digest[:])
	record := map[string]any{"name": "pytorch", "version": "2.14.1", "fn": "pytorch.conda", "paths_data": map[string]any{"paths": []map[string]string{{"_path": "library", "path_type": "hardlink", "sha256": hash}}}}
	b, _ := json.Marshal(record)
	if os.WriteFile(filepath.Join(native, "conda-meta/pytorch.json"), b, 0600) != nil {
		t.Fatal("fixture")
	}
	if err := i.verifyNativeInference(dir); err != nil {
		t.Fatal("valid inventory rejected", err)
	}
	if os.WriteFile(filepath.Join(native, "library"), []byte("corrupt"), 0600) != nil {
		t.Fatal("fixture")
	}
	if i.verifyNativeInference(dir) == nil {
		t.Fatal("modified library accepted")
	}
	if os.Remove(filepath.Join(native, "library")) != nil {
		t.Fatal("fixture")
	}
	if os.Symlink(filepath.Join(t.TempDir(), "external"), filepath.Join(native, "library")) == nil && i.verifyNativeInference(dir) == nil {
		t.Fatal("escaped library accepted")
	}
}

func TestNativeInferenceNotUsedByOtherPlatformsOrCandidateProfiles(t *testing.T) {
	for _, pair := range [][2]string{{"darwin-aarch64", ProductionRuntimeProfile}, {"windows-x64", ProductionRuntimeProfile}, {"darwin-x64", SecurityCandidateProfile}} {
		m, _ := LoadManifest()
		i := &Installer{Manifest: m, Platform: Platform{ID: pair[0]}, RuntimeProfile: pair[1]}
		if i.nativeInference() != nil {
			t.Fatal("native stack applied outside Intel production")
		}
		if err := i.installNativeInference(context.Background(), nil, "", "", nil); err != nil {
			t.Fatal(err)
		}
	}
}
