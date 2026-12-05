package application

import (
	"encoding/json"

	"liberty.local/liberty/internal/contracts"
	"liberty.local/liberty/internal/domain"
	"testing"
)

func TestChallengeContractsCoverAllGamesAndReplay(t *testing.T) {
	validator, err := contracts.Shared()
	if err != nil {
		t.Fatal(err)
	}
	check := func(kind string, value any) {
		t.Helper()
		b, e := json.Marshal(value)
		if e != nil {
			t.Fatal(e)
		}
		if e = validator.Validate("https://liberty.local/schemas/work-challenge/v1/"+kind, b); e != nil {
			t.Fatal(kind, e, string(b))
		}
	}
	check("command", ChallengeCommand{RulesVersion: 1, Action: "start", Level: 2})
	for _, key := range []string{"mine", "factory", "farm", "convenience-store"} {
		save := domain.ChallengeSave{RulesVersion: 1, ID: "synthetic", Revision: 1, Key: key, Level: 2, Actions: []domain.ChallengeAction{}}
		check("save", save)
		round, e := domain.ReplayChallenge(save)
		if e != nil {
			t.Fatal(e)
		}
		state := round.Snapshot()
		check("state", state)
	}
	if validator.Validate("https://liberty.local/schemas/work-challenge/v1/command", []byte(`{"rulesVersion":1,"id":"","revision":0,"action":"start","target":999,"value":0,"level":0}`)) == nil {
		t.Fatal("unbounded input")
	}
}
