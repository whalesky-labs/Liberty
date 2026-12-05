package domain

import (
	"errors"
	"slices"
)

var ErrChallengeAction = errors.New("challenge_action_unavailable")

const ChallengeRulesVersion = 1
const ChallengeMaxActions = 1000

type ChallengeAction struct {
	Action string `json:"action"`
	Target int    `json:"target"`
	Value  int    `json:"value"`
}
type ChallengeSave struct {
	ID           string            `json:"id"`
	RulesVersion int               `json:"rulesVersion"`
	Key          string            `json:"key"`
	Level        int               `json:"level"`
	Revision     uint64            `json:"revision"`
	Actions      []ChallengeAction `json:"actions"`
}
type ChallengeRecord struct {
	Key         string `json:"key"`
	Level       int    `json:"level"`
	Best        int    `json:"best"`
	Completions int    `json:"completions"`
}
type ChallengeSnapshot struct {
	ID           string            `json:"id"`
	Revision     uint64            `json:"revision"`
	RulesVersion int               `json:"rulesVersion"`
	Key          string            `json:"key"`
	Level        int               `json:"level"`
	Phase        string            `json:"phase"`
	Score        int               `json:"score"`
	Mine         *MineSnapshot     `json:"mine,omitempty"`
	Shop         *ShopRound        `json:"shop,omitempty"`
	Factory      *FactoryRound     `json:"factory,omitempty"`
	Garden       *GardenRound      `json:"garden,omitempty"`
	Records      []ChallengeRecord `json:"records"`
}
type ChallengeRound struct {
	key       string
	level     int
	paused    bool
	abandoned bool
	mine      *MineRound
	shop      *ShopRound
	factory   *FactoryRound
	garden    *GardenRound
}

func NewChallengeRound(key string, level int) (*ChallengeRound, error) {
	if level < 0 || level > 2 {
		return nil, ErrChallengeAction
	}
	r := &ChallengeRound{key: key, level: level}
	switch key {
	case "mine":
		r.mine, _ = NewMineRound(level)
	case "convenience-store":
		r.shop = NewShopRound(level)
	case "factory":
		r.factory = NewFactoryRound(level)
	case "farm":
		r.garden = NewGardenRound(level)
	default:
		return nil, ErrChallengeAction
	}
	return r, nil
}
func ReplayChallenge(save ChallengeSave) (*ChallengeRound, error) {
	if save.RulesVersion != ChallengeRulesVersion || len(save.Actions) > ChallengeMaxActions {
		return nil, ErrChallengeAction
	}
	r, err := NewChallengeRound(save.Key, save.Level)
	if err != nil {
		return nil, err
	}
	for _, a := range save.Actions {
		if err = r.Apply(a); err != nil {
			return nil, err
		}
	}
	return r, nil
}
func (r *ChallengeRound) Snapshot() ChallengeSnapshot {
	s := ChallengeSnapshot{RulesVersion: 1, Key: r.key, Level: r.level, Records: []ChallengeRecord{}}
	switch r.key {
	case "mine":
		m := r.mine.Snapshot()
		s.Mine = &m
		s.Phase = m.Phase
		s.Score = m.Score
	case "convenience-store":
		shop := *r.shop
		shop.Customers = slices.Clone(r.shop.Customers)
		s.Shop = &shop
		s.Phase = r.shop.Phase
		s.Score = r.shop.Score
	case "factory":
		factory := *r.factory
		for i := range factory.Tiles {
			factory.Tiles[i].Parts = slices.Clone(r.factory.Tiles[i].Parts)
		}
		s.Factory = &factory
		s.Phase = r.factory.Phase
		s.Score = r.factory.Score
	case "farm":
		garden := *r.garden
		s.Garden = &garden
		s.Phase = r.garden.Phase
		s.Score = r.garden.Score
	}
	if r.paused {
		s.Phase = "paused"
	}
	if r.abandoned {
		s.Phase = "abandoned"
	}
	return s
}
func ChallengeEnded(phase string) bool {
	return phase == "completed" || phase == "failed" || phase == "returned" || phase == "exhausted" || phase == "abandoned"
}
func (r *ChallengeRound) Apply(a ChallengeAction) error {
	if a.Target < 0 || a.Target > 48 || a.Value < 0 || a.Value > 6 {
		return ErrChallengeAction
	}
	phase := r.Snapshot().Phase
	if r.key == "factory" && a.Action == "reset" && (phase == "completed" || phase == "failed") {
		return r.factory.Apply(a.Action, a.Target, a.Value)
	}
	if a.Action == "resume" && r.paused {
		r.paused = false
		return nil
	}
	if ChallengeEnded(phase) {
		return ErrChallengeAction
	}
	if a.Action == "abandon" {
		r.abandoned = true
		return nil
	}
	if a.Action == "pause" && !r.paused {
		r.paused = true
		return nil
	}
	if r.paused {
		return ErrChallengeAction
	}
	switch r.key {
	case "mine":
		return r.mine.Apply(a.Action, a.Target)
	case "convenience-store":
		return r.shop.Apply(a.Action, a.Target, a.Value)
	case "factory":
		return r.factory.Apply(a.Action, a.Target, a.Value)
	case "farm":
		return r.garden.Apply(a.Action, a.Target, a.Value)
	}
	return ErrChallengeAction
}
