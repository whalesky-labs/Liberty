package application

import (
	"context"
	"errors"
	"testing"

	"liberty.local/liberty/internal/domain"
)

func TestRuntimeSetupRetriesOnlyMissingComponents(t *testing.T) {
	store, backend := newRuntimeMemory(), newRuntimeBackendFixture()
	store.put(readyRuntime("python"))
	store.put(readyRuntime("model"))
	calls := make(chan string, 4)
	backend.install = func(_ context.Context, component string, generation int64) (domain.RuntimeArtifact, error) {
		calls <- component
		if generation == 1 {
			return domain.RuntimeArtifact{}, errors.New("download failed")
		}
		return fixtureRuntimeArtifact(generation), nil
	}
	r := NewRuntimeManager(store, backend)
	defer r.Close()
	ctx := context.Background()
	if err := r.PrepareSetup(ctx, "invalid"); !errors.Is(err, domain.ErrRuntimeSource) {
		t.Fatal(err)
	}
	if err := r.PrepareSetup(ctx, "official"); err != nil {
		t.Fatal(err)
	}
	awaitRuntime(t, store, "ffmpeg", "managed", func(s domain.RuntimeComponent) bool { return s.Operation.Kind == "failed" })
	if err := r.PrepareSetup(ctx, "official"); err != nil {
		t.Fatal(err)
	}
	awaitRuntime(t, store, "ffmpeg", "managed", func(s domain.RuntimeComponent) bool { return s.Ready() })
	if err := r.PrepareSetup(ctx, "official"); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || <-calls != "ffmpeg" || <-calls != "ffmpeg" {
		t.Fatal("setup replaced ready components")
	}
	panel, err := r.Panel(ctx)
	if err != nil || !panel.Overview.ShellReady {
		t.Fatal("setup did not reach verified ready state", err)
	}
}
