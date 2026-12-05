package schema

import (
	"context"
	"reflect"
	"testing"
)

func TestChallengeV15MigrationAtomicRetryAndRepeat(t *testing.T) {
	ctx := context.Background()
	db, path := database(t)
	if _, err := Apply(ctx, db, path, nil); err != nil {
		t.Fatal(err)
	}
	exec(t, db, `DROP TABLE work_challenge_saves;DROP TABLE work_challenge_records;UPDATE app_meta SET value='14' WHERE key='schema_version';CREATE TABLE work_challenge_records(collision TEXT)`)
	if _, err := Apply(ctx, db, path, nil); err == nil {
		t.Fatal("accepted collision")
	}
	if scalar(t, db, `SELECT value FROM app_meta WHERE key='schema_version'`) != "14" || scalar(t, db, `SELECT count(*) FROM sqlite_master WHERE name='work_challenge_saves'`) != "0" {
		t.Fatal("migration not atomic")
	}
	exec(t, db, `DROP TABLE work_challenge_records`)
	if result, err := Apply(ctx, db, path, nil); err != nil || result.FromVersion != 14 || result.Version != 15 {
		t.Fatal(result, err)
	}
	before := snapshot(t, db)
	if _, err := Apply(ctx, db, path, nil); err != nil || !reflect.DeepEqual(before, snapshot(t, db)) {
		t.Fatal("repeat migration changed state", err)
	}
}
