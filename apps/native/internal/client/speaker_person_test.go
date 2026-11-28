package client

import (
	"context"
	"errors"
	"liberty.local/liberty/internal/domain"
	"testing"
	"time"
)

type delayedPeople struct {
	reads   chan context.Context
	finish  chan struct{}
	writes  int
	failure error
}

func (p *delayedPeople) SpeakerMembers(ctx context.Context) ([]domain.MeetingMember, error) {
	p.reads <- ctx
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-p.finish:
		return []domain.MeetingMember{{ID: "one", Name: "Synthetic"}}, nil
	}
}
func (p *delayedPeople) AssignSpeaker(context.Context, domain.SpeakerAssignment) error {
	p.writes++
	return p.failure
}
func TestSpeakerPeopleCloseRejectsLateReadAndPreservesFailedDraft(t *testing.T) {
	callbacks := make(chan func(), 10)
	port := &delayedPeople{reads: make(chan context.Context, 2), finish: make(chan struct{}), failure: errors.New("synthetic")}
	saved := 0
	c := NewSpeakerPeople(port, func(fn func()) { callbacks <- fn }, func() {}, func() { saved++ })
	result := domain.Result{Transcript: []domain.Segment{{ID: "one", Text: "Synthetic"}}}
	c.Begin(result, result.Transcript[0], true)
	select {
	case <-port.reads:
	case <-time.After(time.Second):
		t.Fatal("read not started")
	}
	close(port.finish)
	(<-callbacks)()
	c.Name = "Custom person"
	c.Save(nil)
	(<-callbacks)()
	if c.Error == nil || c.Original == nil || c.Name != "Custom person" || saved != 0 || port.writes != 1 {
		t.Fatal("failed mutation discarded draft")
	}
	c.Close()
	before := len(c.Members)
	c.Refresh()
	c.Save(nil)
	if len(c.Members) != before || port.writes != 1 {
		t.Fatal("closed controller accepted work")
	}
	p2 := &delayedPeople{reads: make(chan context.Context, 1), finish: make(chan struct{})}
	c2 := NewSpeakerPeople(p2, func(fn func()) { callbacks <- fn }, func() {}, func() { t.Error("late saved") })
	c2.Refresh()
	<-p2.reads
	c2.Close()
	(<-callbacks)()
	if len(c2.Members) != 0 {
		t.Fatal("late read published")
	}
}

func TestPersonResetDoesNotAdvanceRevisionFence(t *testing.T) {
	name := "Original"
	c := &SpeakerPeopleController{Original: &domain.Segment{ID: "s1", Speaker: &name}, Name: "Unsaved", MemberID: "other", SaveMember: true, Revision: "initial"}
	c.ResetSelection()
	if c.Name != "Original" || c.MemberID != "" || c.SaveMember || c.Revision != "initial" {
		t.Fatal("reset changed identity fence or failed to restore fields")
	}
}
