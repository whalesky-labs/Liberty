package schema

import (
	"context"
	"reflect"
	"testing"
)

func TestSpeakerPersonV14MigrationRollsBackAndRetries(t *testing.T) {
	ctx := context.Background()
	db, path := database(t)
	if _, err := Apply(ctx, db, path, nil); err != nil {
		t.Fatal(err)
	}
	exec(t, db, `DROP TABLE work_challenge_records;DROP TABLE work_challenge_saves;DROP TRIGGER segment_people_renamed;DROP TABLE segment_people;ALTER TABLE meeting_drafts DROP COLUMN people_sha256;UPDATE app_meta SET value='13' WHERE key='schema_version';INSERT INTO meeting_members(id,name,created_at,updated_at) VALUES('retained','Synthetic person','now','now');CREATE TABLE segment_people(collision TEXT)`)
	if _, err := Apply(ctx, db, path, nil); err == nil {
		t.Fatal("schema collision accepted")
	}
	if scalar(t, db, `SELECT value FROM app_meta WHERE key='schema_version'`) != "13" {
		t.Fatal("failed migration advanced version")
	}
	exec(t, db, `DROP TABLE segment_people`)
	result, err := Apply(ctx, db, path, nil)
	if err != nil || result.FromVersion != 13 || result.Version != 15 || result.Backup == "" {
		t.Fatal("v13 upgrade", result, err)
	}
	if scalar(t, db, `SELECT name FROM meeting_members WHERE id='retained'`) != "Synthetic person" {
		t.Fatal("existing person changed")
	}
	before := snapshot(t, db)
	if _, err := Apply(ctx, db, path, nil); err != nil || !reflect.DeepEqual(before, snapshot(t, db)) {
		t.Fatal("repeat applied migration", err)
	}
}
