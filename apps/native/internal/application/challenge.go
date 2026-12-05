package application

import (
	"context"
	"crypto/rand"

	"liberty.local/liberty/internal/domain"
)

type ChallengeRepository interface {
	LoadChallenge(context.Context, string) (*domain.ChallengeSave, []domain.ChallengeRecord, error)
	SaveChallenge(context.Context, domain.ChallengeSave, uint64, *domain.ChallengeRecord) error
}
type ChallengeCommand struct {
	RulesVersion int    `json:"rulesVersion"`
	ID           string `json:"id"`
	Revision     uint64 `json:"revision"`
	Action       string `json:"action"`
	Target       int    `json:"target"`
	Value        int    `json:"value"`
	Level        int    `json:"level"`
}

func (w *Work) Challenge(ctx context.Context, key string) (domain.ChallengeSnapshot, error) {
	repo, ok := w.repository.(ChallengeRepository)
	if !ok {
		return domain.ChallengeSnapshot{}, domain.ErrChallengeAction
	}
	save, records, err := repo.LoadChallenge(ctx, key)
	if err != nil {
		return domain.ChallengeSnapshot{}, err
	}
	if save == nil {
		return domain.ChallengeSnapshot{Key: key, RulesVersion: 1, Phase: "ready", Records: records}, nil
	}
	r, err := domain.ReplayChallenge(*save)
	if err != nil {
		return domain.ChallengeSnapshot{}, err
	}
	s := r.Snapshot()
	s.ID = save.ID
	s.Revision = save.Revision
	s.Records = records
	return s, nil
}
func (w *Work) ChallengeAct(ctx context.Context, key string, q ChallengeCommand) (domain.ChallengeSnapshot, error) {
	repo, ok := w.repository.(ChallengeRepository)
	if !ok || q.RulesVersion != 1 || q.Target < 0 || q.Target > 48 || q.Value < 0 || q.Value > 6 || q.Level < 0 || q.Level > 2 {
		return domain.ChallengeSnapshot{}, domain.ErrChallengeAction
	}
	old, _, err := repo.LoadChallenge(ctx, key)
	if err != nil {
		return domain.ChallengeSnapshot{}, err
	}
	var revision uint64
	var id string
	if old != nil {
		revision = old.Revision
		id = old.ID
	}
	if q.Revision != revision || q.ID != id {
		return domain.ChallengeSnapshot{}, domain.ErrChallengeAction
	}
	var save domain.ChallengeSave
	var r *domain.ChallengeRound
	if q.Action == "start" {
		if old != nil {
			previous, e := domain.ReplayChallenge(*old)
			if e != nil {
				return domain.ChallengeSnapshot{}, e
			}
			if !domain.ChallengeEnded(previous.Snapshot().Phase) {
				return domain.ChallengeSnapshot{}, domain.ErrChallengeAction
			}
		}
		r, err = domain.NewChallengeRound(key, q.Level)
		save = domain.ChallengeSave{ID: rand.Text(), RulesVersion: 1, Key: key, Level: q.Level, Actions: []domain.ChallengeAction{}}
	} else {
		if old == nil || (len(old.Actions) >= domain.ChallengeMaxActions && q.Action != "abandon") {
			return domain.ChallengeSnapshot{}, domain.ErrChallengeAction
		}
		save = *old
		if len(save.Actions) >= domain.ChallengeMaxActions && q.Action == "abandon" {
			save.Actions = []domain.ChallengeAction{}
		}
		r, err = domain.ReplayChallenge(save)
		if err == nil {
			a := domain.ChallengeAction{Action: q.Action, Target: q.Target, Value: q.Value}
			err = r.Apply(a)
			if err == nil {
				save.Actions = append(save.Actions, a)
			}
		}
	}
	if err != nil {
		return domain.ChallengeSnapshot{}, err
	}
	save.Revision = revision + 1
	s := r.Snapshot()
	var record *domain.ChallengeRecord
	if s.Phase == "completed" || s.Phase == "returned" {
		record = &domain.ChallengeRecord{Key: key, Level: save.Level, Best: s.Score, Completions: 1}
	}
	if err = repo.SaveChallenge(ctx, save, revision, record); err != nil {
		return domain.ChallengeSnapshot{}, err
	}
	return w.Challenge(ctx, key)
}
