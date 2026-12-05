package client

import (
	"context"

	"liberty.local/liberty/internal/application"
	"liberty.local/liberty/internal/domain"
	"testing"
)

type challengeCall struct {
	q     *application.ChallengeCommand
	reply chan domain.ChallengeSnapshot
}
type challengePort struct{ calls chan challengeCall }

func (p challengePort) Challenge(_ context.Context, _ string) (domain.ChallengeSnapshot, error) {
	c := challengeCall{reply: make(chan domain.ChallengeSnapshot, 1)}
	p.calls <- c
	return <-c.reply, nil
}
func (p challengePort) ChallengeAct(_ context.Context, _ string, q application.ChallengeCommand) (domain.ChallengeSnapshot, error) {
	c := challengeCall{q: &q, reply: make(chan domain.ChallengeSnapshot, 1)}
	p.calls <- c
	return <-c.reply, nil
}
func TestChallengeControllerCloseWaitsForWriteThenPauses(t *testing.T) {
	p := challengePort{make(chan challengeCall, 4)}
	dispatch := make(chan func(), 4)
	changes := 0
	c := NewChallengeController(p, "farm", func(fn func()) { dispatch <- fn }, func() { changes++ })
	c.Load()
	load := receive(t, p.calls)
	load.reply <- domain.ChallengeSnapshot{ID: "test", Key: "farm", Revision: 1, Phase: "playing"}
	receive(t, dispatch)()
	if !c.Apply(application.ChallengeCommand{RulesVersion: 1, ID: "test", Revision: 1, Action: "water"}) {
		t.Fatal("rejected action")
	}
	write := receive(t, p.calls)
	c.Close()
	before := changes
	write.reply <- domain.ChallengeSnapshot{ID: "test", Key: "farm", Revision: 2, Phase: "playing"}
	receive(t, dispatch)()
	pause := receive(t, p.calls)
	if pause.q == nil || pause.q.Action != "pause" || pause.q.Revision != 2 {
		t.Fatal("close did not pause committed revision")
	}
	pause.reply <- domain.ChallengeSnapshot{ID: "test", Key: "farm", Revision: 3, Phase: "paused"}
	receive(t, dispatch)()
	if changes != before {
		t.Fatal("closed controller published late callback")
	}
}

func TestChallengeControllerReloadUsesReadPort(t *testing.T) {
	p := challengePort{make(chan challengeCall, 2)}
	dispatch := make(chan func(), 2)
	c := NewChallengeController(p, "mine", func(fn func()) { dispatch <- fn }, func() {})
	c.State = domain.ChallengeSnapshot{ID: "saved", Key: "mine", Revision: 4, Phase: "paused"}
	if !c.Apply(application.ChallengeCommand{RulesVersion: 1, ID: "saved", Revision: 4, Action: "reload"}) {
		t.Fatal("retry rejected")
	}
	call := receive(t, p.calls)
	if call.q != nil {
		t.Fatal("retry wrote a game action")
	}
	call.reply <- domain.ChallengeSnapshot{ID: "saved", Key: "mine", Revision: 5, Phase: "paused"}
	receive(t, dispatch)()
	if c.State.Revision != 5 || c.Busy || c.Error != nil {
		t.Fatal("retry did not reconcile")
	}
	c.Close()
}
