package client

import (
	"testing"
	"time"

	"liberty.local/liberty/internal/domain"
)

func TestCompanionCaptionFollowsCurrentSpeechAndClearsOnExit(t *testing.T) {
	c := &LiveController{Snapshot: domain.LiveSnapshot{
		Session:  domain.LiveSession{ID: "current", State: "listening"},
		Segments: []domain.LiveSegment{{SessionID: "current", ID: 1, Text: "Final original", Translation: "Translated text"}},
		Partial:  &domain.LiveSegment{SessionID: "current", ID: 2, Text: "Words arriving now"},
	}, Selected: &domain.LiveSession{ID: "history"}, Segments: []domain.LiveSegment{{Text: "Historical text"}}}
	if got := c.CompanionCaption(); got.Text != "Words arriving now" || got.SessionID != "current" {
		t.Fatal("live partial did not take precedence over final or selected history", got)
	}
	c.Snapshot.Partial.Text = "Words arriving now, corrected"
	if c.CompanionCaption().Text != c.Snapshot.Partial.Text {
		t.Fatal("partial revision was not reflected")
	}
	for _, partial := range []*domain.LiveSegment{nil, {SessionID: "old", Text: "Stale partial"}, {SessionID: "current", Text: " \n "}} {
		c.Snapshot.Partial = partial
		if c.CompanionCaption().Text != "Final original" {
			t.Fatal("final original was replaced by stale, empty, or translated text")
		}
	}
	for _, state := range []string{"paused", "stopping"} {
		c.Snapshot.Session.State = state
		if c.CompanionCaption().Text != "Final original" {
			t.Fatal("pause/flush lost the last caption", state)
		}
	}
	c.Snapshot.Session = domain.LiveSession{ID: "next", State: "preparing"}
	if got := c.CompanionCaption(); got.Text != "" || got.SessionID != "next" {
		t.Fatal("preparing session replayed a previous caption", got)
	}
	for _, state := range []string{"completed", "failed", "interrupted", ""} {
		c.Snapshot.Session.State = state
		if c.CompanionCaption() != (LiveCompanionCaption{}) {
			t.Fatal("ended session leaked speech into idle pet", state)
		}
	}
	c.Snapshot.Session.State = "listening"
	c.closed = true
	if c.CompanionCaption() != (LiveCompanionCaption{}) || (*LiveController)(nil).CompanionCaption() != (LiveCompanionCaption{}) {
		t.Fatal("closed or absent controller retained captions")
	}
}

func TestVisibleCompanionKeepsFastPollingWithMainWindowHidden(t *testing.T) {
	fixture := &liveClientFixture{snapshot: domain.LiveSnapshot{Session: domain.LiveSession{ID: "current", State: "listening"}, Revision: 2}, started: make(chan struct{}, 4)}
	callbacks := make(chan func(), 4)
	c := NewLive(fixture, nil, func(f func()) { callbacks <- f }, func() {})
	defer c.Close()
	c.Snapshot = fixture.snapshot
	c.Snapshot.Revision = 1
	c.lastPoll = time.Now()
	c.Poll()
	select {
	case <-fixture.started:
		t.Fatal("hidden idle surfaces were not throttled")
	default:
	}
	c.SetCompanionVisible(true)
	receive(t, callbacks)()
	receive(t, fixture.started)
	fixture.snapshot.Revision++
	fixture.snapshot.Partial = &domain.LiveSegment{SessionID: "current", ID: 1, Text: "New speech"}
	c.Poll()
	receive(t, callbacks)()
	receive(t, fixture.started)
	if c.CompanionCaption().Text != "New speech" {
		t.Fatal("visible pet waited for the hidden-window throttle")
	}
	c.SetCompanionVisible(false)
	c.lastPoll = time.Now()
	c.Poll()
	select {
	case <-fixture.started:
		t.Fatal("closing the pet did not restore hidden-window throttle")
	default:
	}
	if len(fixture.controlled) != 0 {
		t.Fatal("display visibility changed audio capture")
	}
}
