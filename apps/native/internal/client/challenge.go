package client

import (
	"context"
	"time"

	"liberty.local/liberty/internal/application"
	"liberty.local/liberty/internal/domain"
)

type ChallengeService interface {
	Challenge(context.Context, string) (domain.ChallengeSnapshot, error)
	ChallengeAct(context.Context, string, application.ChallengeCommand) (domain.ChallengeSnapshot, error)
}

// ChallengeController keeps IO off the native dispatcher, reconciles failed
// writes by reading the committed state, and pauses a page before it is closed.
type ChallengeController struct {
	State        domain.ChallengeSnapshot
	Busy         bool
	Error        error
	service      ChallengeService
	key          string
	dispatch     func(func())
	changed      func()
	closed       bool
	pausePending bool
}

func NewChallengeController(service ChallengeService, key string, dispatch func(func()), changed func()) *ChallengeController {
	return &ChallengeController{service: service, key: key, dispatch: dispatch, changed: changed, State: domain.ChallengeSnapshot{Key: key, Phase: "loading", Records: []domain.ChallengeRecord{}}}
}
func (c *ChallengeController) Load() { c.run(nil) }
func (c *ChallengeController) Apply(q application.ChallengeCommand) bool {
	if c.closed || c.Busy || q.ID != c.State.ID || q.Revision != c.State.Revision {
		return false
	}
	if q.Action == "reload" && q.RulesVersion == domain.ChallengeRulesVersion {
		c.run(nil)
		return true
	}
	c.run(&q)
	return true
}
func (c *ChallengeController) run(q *application.ChallengeCommand) {
	if c.Busy {
		return
	}
	c.Busy = true
	c.Error = nil
	if !c.closed {
		c.changed()
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		var state domain.ChallengeSnapshot
		var err error
		if q == nil {
			state, err = c.service.Challenge(ctx, c.key)
		} else {
			state, err = c.service.ChallengeAct(ctx, c.key, *q)
		}
		if err != nil {
			if fresh, e := c.service.Challenge(ctx, c.key); e == nil {
				state = fresh
			}
		}
		c.dispatch(func() {
			c.Busy = false
			c.Error = err
			if state.Key != "" {
				c.State = state
			}
			if c.pausePending {
				c.pausePending = false
				c.Pause()
			}
			if !c.closed {
				c.changed()
			}
		})
	}()
}
func (c *ChallengeController) Pause() {
	if c.Busy {
		c.pausePending = true
		return
	}
	if c.State.ID != "" && !domain.ChallengeEnded(c.State.Phase) && c.State.Phase != "paused" {
		c.run(&application.ChallengeCommand{RulesVersion: 1, ID: c.State.ID, Revision: c.State.Revision, Action: "pause"})
	}
}
func (c *ChallengeController) Close() { c.closed = true; c.Pause() }
