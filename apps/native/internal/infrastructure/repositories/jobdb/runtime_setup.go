package jobdb

import "context"

// Existing app_meta stores local UI decisions without a schema change. Model
// readiness remains derived from verified runtime artifacts, never this flag.
func (s *Store) RuntimeSetupRequired(ctx context.Context) (bool, error) {
	var required bool
	err := s.db.QueryRowContext(ctx, `SELECT
 NOT EXISTS(SELECT 1 FROM app_meta WHERE key='native_runtime_setup_seen' AND value='1')
 AND NOT EXISTS(SELECT 1 FROM jobs)
 AND NOT EXISTS(SELECT 1 FROM live_sessions)
 AND NOT EXISTS(SELECT 1 FROM runtime_component_state WHERE operation_generation>0 OR availability='ready')
 AND NOT EXISTS(SELECT 1 FROM app_settings WHERE id=1 AND
 (processing_mode='remote' OR runtime_download_source<>'' OR python_runtime_source='system' OR ffmpeg_runtime_source='system' OR python_path<>'' OR ffmpeg_path<>''))`).Scan(&required)
	if err != nil {
		return false, ErrDatabase
	}
	return required, nil
}

func (s *Store) DismissRuntimeSetup(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `INSERT INTO app_meta(key,value) VALUES('native_runtime_setup_seen','1') ON CONFLICT(key) DO UPDATE SET value=excluded.value`); err != nil {
		return ErrDatabase
	}
	return nil
}
