package application

import (
	"context"
	"liberty.local/liberty/internal/domain"
)

type SpeakerPeople interface {
	Members(context.Context) ([]domain.MeetingMember, error)
	AssignSpeaker(context.Context, string, domain.SpeakerAssignment) error
}

// The composition root supplies the local repository through these two narrow
// operations; the meeting view never receives a directory-wide writer.
func (s *WindowScopes) EnableSpeakerPeople(service SpeakerPeople) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.people = service
}

func (g *JobWindow) SpeakerMembers(ctx context.Context) ([]domain.MeetingMember, error) {
	if g == nil || g.owner == nil {
		return nil, ErrWindowScope
	}
	release, err := g.lockMutation(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	g.owner.mu.Lock()
	service := g.owner.people
	allowed := g.authorized() && g.role == Workbench && g.source == "local" && service != nil
	g.owner.mu.Unlock()
	if !allowed {
		return nil, ErrWindowScope
	}
	return service.Members(ctx)
}
func (g *JobWindow) AssignSpeaker(ctx context.Context, assignment domain.SpeakerAssignment) error {
	if g == nil || g.owner == nil {
		return ErrWindowScope
	}
	release, err := g.lockMutation(ctx)
	if err != nil {
		return err
	}
	defer release()
	g.owner.mu.Lock()
	service := g.owner.people
	allowed := g.authorized() && g.role == Workbench && g.source == "local" && g.owner.writer != nil && service != nil
	g.owner.mu.Unlock()
	if !allowed {
		return ErrWindowScope
	}
	if err := assignment.Validate(); err != nil {
		return err
	}
	if assignment.Selection.SaveMember {
		assignment.Selection.NewMemberID = resourceID("member")
	}
	return service.AssignSpeaker(ctx, g.id, assignment)
}
