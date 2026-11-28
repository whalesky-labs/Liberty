package application

import (
	"context"
	"errors"
	"liberty.local/liberty/internal/domain"
	"testing"
)

type speakerPeoplePort struct {
	reads, writes int
	id            string
}

func (p *speakerPeoplePort) Members(context.Context) ([]domain.MeetingMember, error) {
	p.reads++
	return []domain.MeetingMember{{ID: "person", Name: "Synthetic"}}, nil
}
func (p *speakerPeoplePort) AssignSpeaker(_ context.Context, id string, _ domain.SpeakerAssignment) error {
	p.writes++
	p.id = id
	return nil
}
func TestSpeakerPeopleRequireBoundLocalWritableWorkbench(t *testing.T) {
	ctx := context.Background()
	ports := &speakerPeoplePort{}
	owner := NewWindowScopes(nil)
	owner.EnableSpeakerPeople(ports)
	grant := &JobWindow{owner: owner, role: Workbench, source: "local", id: "job-1700000000000-1", mutation: make(chan struct{}, 1)}
	owner.current[Workbench] = grant
	if members, err := grant.SpeakerMembers(ctx); err != nil || len(members) != 1 {
		t.Fatal(err)
	}
	assignment := domain.SpeakerAssignment{Original: domain.Segment{ID: "segment"}, Revision: domain.SummaryHash(nil), Selection: domain.PersonSelection{Name: "Synthetic"}}
	if !errors.Is(grant.AssignSpeaker(ctx, assignment), ErrWindowScope) {
		t.Fatal("read-only workbench wrote person")
	}
	owner.EnableEditing(&speakerWrites{})
	if err := grant.AssignSpeaker(ctx, assignment); err != nil || ports.id != grant.id {
		t.Fatal("assignment not bound", err)
	}
	grant.source = "remote"
	if _, err := grant.SpeakerMembers(ctx); !errors.Is(err, ErrWindowScope) {
		t.Fatal("remote accessed local directory")
	}
	if !errors.Is(grant.AssignSpeaker(ctx, assignment), ErrWindowScope) {
		t.Fatal("remote wrote local person")
	}
	grant.source = "local"
	grant.Close()
	if _, err := grant.SpeakerMembers(ctx); !errors.Is(err, ErrWindowScope) {
		t.Fatal("revoked scope read directory")
	}
	if ports.writes != 1 {
		t.Fatal("unauthorized mutation", ports.writes)
	}
}
