//go:build runtime_acceptance

package managed

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Explicit, disposable directory only; no microphone, user database or profile.
func TestNativeInferenceFreshInstallationAcceptance(t *testing.T) {
	root, platform := os.Getenv("LIBERTY_INFERENCE_ACCEPTANCE_ROOT"), os.Getenv("LIBERTY_INFERENCE_ACCEPTANCE_PLATFORM")
	if root == "" {
		t.Skip("explicit isolated runtime root required")
	}
	if !filepath.IsAbs(root) {
		t.Fatal("absolute acceptance directory required")
	}
	marker, err := os.ReadFile(filepath.Join(root, ".native-inference-acceptance"))
	if err != nil || string(marker) != "isolated-native-inference-v1\n" {
		t.Fatal("isolated acceptance marker required")
	}
	i, err := NewInstaller(root, platform)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	a, err := i.InstallTool(ctx, "python", 1, "official", nil)
	if err != nil {
		t.Fatal("fresh managed runtime installation failed", err)
	}
	if err := i.validate(ctx, "python", a.Path, true, nil); err != nil {
		t.Fatal("installed runtime validation failed", err)
	}
	if platform == "darwin-x64" {
		dir, err := i.generation("python", 1)
		if err != nil || !i.nativeInferenceReady(dir) {
			t.Fatal("native package inventory differs")
		}
	}
	t.Log("Pinned interpreter, dependencies and CPU inference imports verified; model quality is a separate acceptance.")
}
