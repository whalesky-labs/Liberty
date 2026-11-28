package client

import (
	"context"
	"errors"
	"liberty.local/liberty/internal/domain"
	"testing"
)

type manualSavePort struct {
	err   error
	draft domain.MeetingDraft
}

func (p *manualSavePort) SaveMeetingDraft(_ context.Context, draft domain.MeetingDraft) error {
	p.draft = draft
	return p.err
}
func TestNotesSaveThenOnlyContinuesAfterSuccessfulCommit(t *testing.T) {
	callbacks := make(chan func(), 4)
	port := &manualSavePort{err: errors.New("synthetic")}
	continuations := 0
	c := NewNotes(port, func(fn func()) { callbacks <- fn }, func() {}, func() {})
	defer c.Close()
	name := "Same"
	r := domain.Result{Transcript: []domain.Segment{{ID: "one", Speaker: &name, Text: "Synthetic", Person: &domain.SpeakerPerson{Key: "one", MemberID: "person", Name: name, Label: name}}}}
	c.Begin(r)
	c.Overview = "Manual draft"
	c.SaveThen(func() { continuations++ })
	(<-callbacks)()
	if !c.Editing || c.Error == nil || continuations != 0 {
		t.Fatal("failed save advanced export")
	}
	port.err = nil
	c.SaveThen(func() { continuations++ })
	(<-callbacks)()
	if c.Editing || continuations != 1 || port.draft.PeopleSHA256 != domain.PersonEvidence(r.Transcript) {
		t.Fatal("successful save lost identity evidence or continuation")
	}
}
