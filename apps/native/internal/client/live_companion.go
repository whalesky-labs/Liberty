package client

import (
	"strings"

	"liberty.local/liberty/internal/domain"
)

// LiveCompanionCaption is an in-memory projection, never a pet ledger event.
type LiveCompanionCaption struct {
	SessionID, State, Text string
}

func (c *LiveController) CompanionCaption() LiveCompanionCaption {
	if c == nil || c.closed || c.Snapshot.Session.ID == "" || !domain.LiveActive(c.Snapshot.Session.State) {
		return LiveCompanionCaption{}
	}
	snapshot := c.Snapshot
	caption := LiveCompanionCaption{SessionID: snapshot.Session.ID, State: snapshot.Session.State}
	if caption.State == "preparing" {
		return caption
	}
	if partial := snapshot.Partial; partial != nil && partial.SessionID == caption.SessionID && strings.TrimSpace(partial.Text) != "" {
		caption.Text = partial.Text
		return caption
	}
	for index := len(snapshot.Segments) - 1; index >= 0; index-- {
		segment := snapshot.Segments[index]
		if segment.SessionID == caption.SessionID && strings.TrimSpace(segment.Text) != "" {
			caption.Text = segment.Text
			break
		}
	}
	return caption
}
