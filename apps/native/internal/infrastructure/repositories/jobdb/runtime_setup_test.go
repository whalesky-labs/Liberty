package jobdb

import (
	"context"
	"path/filepath"
	"testing"

	"liberty.local/liberty/internal/domain"
)

func TestRuntimeSetupPersistsDismissalAndPreservesSettings(t *testing.T) {
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "liberty.sqlite3")
	s, _, err := OpenPrepared(ctx, file, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := s.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if needed, err := s.RuntimeSetupRequired(ctx); err != nil || !needed {
		t.Fatal("new profile missing guide", err)
	}
	for range 2 {
		if err := s.DismissRuntimeSetup(ctx); err != nil {
			t.Fatal(err)
		}
	}
	after, err := s.Settings(ctx)
	if err != nil || after.Snapshot != settings.Snapshot {
		t.Fatal("dismiss changed user settings", err)
	}
	s.Close()
	s, _, err = OpenPrepared(ctx, file, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if needed, err := s.RuntimeSetupRequired(ctx); err != nil || needed {
		t.Fatal("dismissal lost on restart", err)
	}
}

func TestRuntimeSetupDoesNotInterruptConfiguredProfiles(t *testing.T) {
	for _, setup := range []func(*Store) error{
		func(s *Store) error { return s.RuntimeDownloadSource(context.Background(), "official") },
		func(s *Store) error { return s.RuntimeSource(context.Background(), "python", "system") },
		func(s *Store) error {
			_, err := s.BeginRuntime(context.Background(), "darwin-aarch64", "model", "managed", "downloading", "acquiring_models", false)
			return err
		},
		func(s *Store) error {
			v := domain.NewRuntimeComponent("python", "managed", "0")
			v.Availability = "ready"
			return s.UpdateRuntime(context.Background(), "darwin-aarch64", v)
		},
	} {
		s := workTestStore(t)
		if err := setup(s); err != nil {
			t.Fatal(err)
		}
		if needed, err := s.RuntimeSetupRequired(context.Background()); err != nil || needed {
			t.Fatal("configured profile treated as new", err)
		}
	}
}
