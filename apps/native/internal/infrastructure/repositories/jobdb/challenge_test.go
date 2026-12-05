package jobdb

import (
	"context"

	"liberty.local/liberty/internal/application"
	"path/filepath"
	"testing"
)

func TestChallengePersistenceReopenConflictAndAtomicRecord(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "challenge.sqlite3")
	db, _, err := OpenPrepared(ctx, path, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	service := application.NewWork(db, nil)
	state, err := service.ChallengeAct(ctx, "mine", application.ChallengeCommand{RulesVersion: 1, Action: "start"})
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range []struct {
		action string
		cell   int
	}{{"move", 38}, {"move", 37}, {"mine", 30}, {"takeCopper", 30}, {"move", 38}, {"move", 39}, {"mine", 32}, {"takeCopper", 32}, {"move", 38}, {"move", 45}} {
		state, err = service.ChallengeAct(ctx, "mine", application.ChallengeCommand{RulesVersion: 1, ID: state.ID, Revision: state.Revision, Action: a.action, Target: a.cell})
		if err != nil {
			t.Fatal(err)
		}
	}
	finish := application.ChallengeCommand{RulesVersion: 1, ID: state.ID, Revision: state.Revision, Action: "extract"}
	if _, err = db.db.Exec(`CREATE TRIGGER reject_record BEFORE INSERT ON work_challenge_records BEGIN SELECT RAISE(ABORT,'synthetic failure');END`); err != nil {
		t.Fatal(err)
	}
	if _, err = service.ChallengeAct(ctx, "mine", finish); err == nil {
		t.Fatal("record fault accepted")
	}
	unchanged, err := service.Challenge(ctx, "mine")
	if err != nil || unchanged.Revision != state.Revision || unchanged.Phase != "playing" {
		t.Fatal("failed record left partial save", err)
	}
	if _, err = db.db.Exec(`DROP TRIGGER reject_record`); err != nil {
		t.Fatal(err)
	}
	state, err = service.ChallengeAct(ctx, "mine", finish)
	if err != nil || state.Score != 10 || len(state.Records) != 1 || state.Records[0].Completions != 1 {
		t.Fatal(state, err)
	}
	if _, err = service.ChallengeAct(ctx, "mine", finish); err == nil {
		t.Fatal("duplicate finish")
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	service = application.NewWork(db, nil)
	restored, err := service.Challenge(ctx, "mine")
	if err != nil || restored.Score != 10 || restored.Records[0].Completions != 1 {
		t.Fatal(restored, err)
	}
	var wallets int
	if err = db.db.QueryRow(`SELECT COUNT(*) FROM pet_wallets`).Scan(&wallets); err != nil || wallets != 0 {
		t.Fatal("challenge touched pet economy", err)
	}
	for _, key := range []string{"farm", "factory", "convenience-store"} {
		started, e := service.ChallengeAct(ctx, key, application.ChallengeCommand{RulesVersion: 1, Action: "start", Level: 1})
		if e != nil {
			t.Fatal(e)
		}
		paused, e := service.ChallengeAct(ctx, key, application.ChallengeCommand{RulesVersion: 1, ID: started.ID, Revision: started.Revision, Action: "pause"})
		if e != nil {
			t.Fatal(e)
		}
		got, e := application.NewWork(db, nil).Challenge(ctx, key)
		if e != nil || got.Phase != "paused" || got.ID != paused.ID {
			t.Fatal("lost paused game", key, e)
		}
	}
}
