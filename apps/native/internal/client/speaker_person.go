package client

import (
	"context"
	"liberty.local/liberty/internal/domain"
)

type SpeakerPeople interface {
	SpeakerMembers(context.Context) ([]domain.MeetingMember, error)
	AssignSpeaker(context.Context, domain.SpeakerAssignment) error
}

// All selector state lives on the UI dispatcher, including drafts when its
// panel is collapsed. Requests cannot publish after the meeting is closed.
type SpeakerPeopleController struct {
	Members               []domain.MeetingMember
	Loading, Busy         bool
	Error, LoadError      error
	Original              *domain.Segment
	All                   bool
	Query, MemberID, Name string
	SaveMember            bool
	Revision              string
	service               SpeakerPeople
	dispatch              func(func())
	changed, saved        func()
	ctx                   context.Context
	cancel                context.CancelFunc
	closed                bool
}

func NewSpeakerPeople(service SpeakerPeople, dispatch func(func()), changed, saved func()) *SpeakerPeopleController {
	ctx, cancel := context.WithCancel(context.Background())
	return &SpeakerPeopleController{service: service, dispatch: dispatch, changed: changed, saved: saved, ctx: ctx, cancel: cancel}
}
func (c *SpeakerPeopleController) Refresh() {
	if c.closed || c.Loading {
		return
	}
	c.Loading = true
	c.changed()
	go func() {
		members, err := c.service.SpeakerMembers(c.ctx)
		c.dispatch(func() {
			if c.closed {
				return
			}
			c.Loading = false
			c.LoadError = err
			if err == nil {
				c.Members = members
			}
			c.changed()
		})
	}()
}
func (c *SpeakerPeopleController) Begin(result domain.Result, segment domain.Segment, all bool) {
	if c.closed || c.Busy {
		return
	}
	copy := segment
	c.Original = &copy
	c.All = all
	c.Revision = domain.SpeakerRevision(result.PrimarySegments())
	c.ResetSelection()
	c.Refresh()
	c.changed()
}
func (c *SpeakerPeopleController) Cancel() {
	if !c.closed && !c.Busy {
		c.Original = nil
		c.Error = nil
		c.changed()
	}
}
func (c *SpeakerPeopleController) Save(text *string) { c.SaveThen(text, nil) }
func (c *SpeakerPeopleController) SaveThen(text *string, done func()) {
	if c.closed || c.Busy || c.Original == nil {
		return
	}
	assignment := domain.SpeakerAssignment{Original: *c.Original, All: c.All, Revision: c.Revision, Text: text, Selection: domain.PersonSelection{MemberID: c.MemberID, Name: c.Name, SaveMember: c.SaveMember}}
	if err := assignment.Validate(); err != nil {
		c.Error = err
		c.changed()
		return
	}
	c.Busy, c.Error = true, nil
	c.changed()
	go func() {
		err := c.service.AssignSpeaker(c.ctx, assignment)
		c.dispatch(func() {
			if c.closed {
				return
			}
			c.Busy, c.Error = false, err
			if err == nil {
				c.Original = nil
				c.saved()
				if done != nil {
					done()
				}
			}
			c.changed()
		})
	}()
}
func (c *SpeakerPeopleController) Close() { c.closed = true; c.cancel() }

// Reset draft fields without advancing the conflict fence to a newer result.
func (c *SpeakerPeopleController) ResetSelection() {
	if c.closed || c.Busy || c.Original == nil {
		return
	}
	segment := *c.Original
	c.Query, c.MemberID, c.Name = "", "", ""
	c.SaveMember = false
	c.Error = nil
	if segment.Person != nil {
		c.MemberID, c.Name = segment.Person.MemberID, segment.Person.Name
	} else if segment.Speaker != nil {
		c.Name = *segment.Speaker
	}
}
