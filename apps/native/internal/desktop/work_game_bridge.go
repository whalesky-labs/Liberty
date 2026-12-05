package desktop

import (
	"crypto/rand"
	"fmt"
	"net/http"
	"slices"
	"time"

	"liberty.local/liberty/internal/application"
	"liberty.local/liberty/internal/client"
	"liberty.local/liberty/internal/domain"
)

// Only work objects from the visible route cross the page boundary. Revision
// identifies a playable state, excluding clocks that change on every poll.
type sceneObject struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Status   string `json:"status"`
	Label    string `json:"label"`
	Action   string `json:"action"`
	Revision string `json:"revision"`
	Art      string `json:"art,omitempty"`
	Hint     string `json:"hint,omitempty"`
	Slot     int64  `json:"slot"`
}

type sceneSeed struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}
type sceneState struct {
	Protocol       int                       `json:"protocol"`
	Session        string                    `json:"session"`
	Frame          uint64                    `json:"frame"`
	Last           uint64                    `json:"last"`
	Scene          string                    `json:"scene"`
	Locale         string                    `json:"locale"`
	Busy           bool                      `json:"busy"`
	Paused         bool                      `json:"paused"`
	Dark           bool                      `json:"dark"`
	Reduced        bool                      `json:"reduced"`
	Objects        []sceneObject             `json:"objects"`
	Seeds          []sceneSeed               `json:"seeds,omitempty"`
	Notice         string                    `json:"notice"`
	Assembly       *sceneAssembly            `json:"assembly,omitempty"`
	Challenge      *domain.ChallengeSnapshot `json:"challenge,omitempty"`
	ChallengeBusy  bool                      `json:"challengeBusy"`
	ChallengeError bool                      `json:"challengeError"`
}
type sceneAssembly struct {
	Order     []int `json:"order"`
	Position  int   `json:"position"`
	Remaining int   `json:"remaining"`
	Ended     bool  `json:"ended"`
}
type sceneCommand struct {
	Protocol  int                           `json:"protocol"`
	Session   string                        `json:"session"`
	Request   uint64                        `json:"request"`
	Action    string                        `json:"action"`
	ID        string                        `json:"id"`
	Revision  string                        `json:"revision"`
	Seed      string                        `json:"seed"`
	Part      int                           `json:"part"`
	Challenge *application.ChallengeCommand `json:"challenge,omitempty"`
}

type workGameSession struct {
	key, token                 string
	last, frame                uint64
	paused                     bool
	round                      *domain.AssemblyRound
	roundObject, roundRevision string
	roundTick                  time.Time
	challenge                  *client.ChallengeController
}

func (s *workGameSession) advanceRound() {
	if s.round == nil {
		return
	}
	now := time.Now()
	if !s.paused {
		s.round.Advance(now.Sub(s.roundTick))
	}
	s.roundTick = now
}

func workSceneKey(route string) string {
	switch route {
	case "/farm":
		return "farm"
	case "/work-market":
		return "market"
	case factoryRoute:
		return "factory"
	case "/work-game/mine":
		return "mine"
	case "/work-game/convenience-store":
		return "convenience-store"
	}
	return ""
}

func newWorkGameSession(key string) *workGameSession {
	return &workGameSession{key: key, token: rand.Text()}
}

func (s *workGameSession) snapshot(c *client.WorkController, locale string) sceneState {
	s.frame++
	v := sceneState{Protocol: 1, Session: s.token, Frame: s.frame, Last: s.last, Scene: s.key, Locale: locale, Busy: c.BusyKey != "", Paused: s.paused, Objects: []sceneObject{}}
	switch s.key {
	case "market":
		if m := c.MarketState; m != nil {
			for _, e := range m.Maps {
				action := ""
				if e.Enabled && e.Status != "locked" && workSceneKey(e.Route) == e.ID {
					action = "enter"
				}
				v.Objects = append(v.Objects, sceneObject{ID: e.ID, Name: workText(locale, e.NameEn, e.NameZh), Status: e.Status, Label: marketStatusLabel(locale, e.Status), Action: action, Revision: e.Status, Slot: int64(len(v.Objects) + 1)})
			}
		}
	case "farm":
		// Preload textures even if the initial repository read is still running.
		crops := domain.FarmCropCatalog()
		if f := c.FarmState; f != nil {
			crops = f.Crops
		}
		for _, crop := range crops {
			v.Seeds = append(v.Seeds, sceneSeed{crop.CropKey, workText(locale, crop.NameEn, crop.NameZh)})
		}
		if f := c.FarmState; f != nil {
			for _, p := range f.Plots {
				o := sceneObject{ID: p.ID, Name: fmt.Sprintf("%s %d", workText(locale, "Plot", "地块"), p.PlotIndex), Status: p.Status, Label: farmStatusLabel(locale, p.Status), Art: farmCropArt(p.CropKey), Slot: p.PlotIndex,
					Revision: fmt.Sprintf("%s/%s/%d/%s", p.UpdatedAt, p.Status, p.StageIndex, p.CropKey)}
				switch p.Status {
				case "empty":
					o.Action = "plant"
				case "needs_water":
					o.Action = "water"
				case "mature":
					o.Action = "harvest"
				default:
					o.Hint = workSeconds(locale, p.RemainingSeconds)
				}
				if p.Crop != nil {
					o.Label = farmCropLabel(locale, p) + " · " + o.Label
				}
				v.Objects = append(v.Objects, o)
			}
			if len(f.Harvests) > 0 {
				h := f.Harvests[0]
				v.Notice = workText(locale, "Last harvest", "上次收获") + " · " + workRewardSummary(locale, h.Rewards, h.LPReward)
			}
		}
	default:
		g := c.GameStates[s.key]
		for _, t := range g.Tasks {
			o := sceneObject{ID: t.ID, Name: gameJobLabel(locale, t.Job), Status: t.Status, Label: workStatusLabel(locale, t.Status), Slot: t.SlotIndex, Revision: fmt.Sprintf("%s/%s/%d/%s", t.UpdatedAt, t.Status, t.StageIndex, t.JobKey)}
			switch t.Status {
			case workIdle:
				o.Action = "start"
			case workNeedsCare:
				o.Action = "care"
			case workClaimable:
				o.Action = "claim"
			default:
				o.Hint = workSeconds(locale, t.RemainingSeconds)
			}
			v.Objects = append(v.Objects, o)
		}
		if len(g.Rewards) > 0 {
			r := g.Rewards[0]
			v.Notice = workText(locale, "Last reward", "上次领取") + " · " + workRewardSummary(locale, r.Rewards, r.LPReward)
		}
		if s.round != nil {
			valid := slices.ContainsFunc(v.Objects, func(o sceneObject) bool {
				return o.ID == s.roundObject && o.Revision == s.roundRevision && o.Action == "care"
			})
			if !valid {
				s.round = nil
			} else {
				s.advanceRound()
				a := s.round.Snapshot()
				order := make([]int, len(a.Order))
				for i, p := range a.Order {
					order[i] = int(p)
				}
				v.Assembly = &sceneAssembly{Order: order, Position: a.Position, Remaining: int(a.Remaining.Round(time.Second) / time.Second), Ended: a.Phase == domain.AssemblyTimedOut}
				if v.Assembly.Ended {
					v.Notice = workText(locale, "Assembly timed out. Start care again.", "装配超时，可重新照看。")
				}
			}
		}
	}
	if c.Error != nil {
		v.Notice = workActionError(locale, c.Error)
		if c.ErrorIsRefresh {
			v.Notice = workText(locale, "Could not refresh the map.", "地图刷新失败。")
		}
	}
	if s.challenge != nil {
		copy := s.challenge.State
		v.Challenge = &copy
		v.ChallengeBusy = s.challenge.Busy
		v.ChallengeError = s.challenge.Error != nil
	}
	return v
}

func (s *workGameSession) command(c *client.WorkController, locale string, q sceneCommand, navigate func(string)) int {
	if q.Protocol != 1 || q.Session != s.token || s.paused || q.Request != s.last+1 {
		return http.StatusConflict
	}
	s.last = q.Request // Consume rejected attempts too. Reconciliation always reads the snapshot.
	if q.Action == "challenge" {
		if q.Challenge == nil || s.challenge == nil || s.challenge.State.Key != s.key || !s.challenge.Apply(*q.Challenge) {
			return http.StatusConflict
		}
		return http.StatusAccepted
	}
	if q.Challenge != nil {
		return http.StatusBadRequest
	}
	if c.BusyKey != "" {
		return http.StatusConflict
	}
	v := s.snapshot(c, locale)
	for _, o := range v.Objects {
		if q.ID != o.ID || q.Revision != o.Revision || o.Action == "" {
			continue
		}
		if s.key == "factory" && o.Action == "care" {
			switch q.Action {
			case "assemble":
				s.round = &domain.AssemblyRound{}
				s.roundTick = time.Now()
				s.round.Start(domain.AssemblySteady, uint64(s.roundTick.UnixNano()))
				s.roundObject, s.roundRevision = o.ID, o.Revision
			case "leave", "fit":
				if s.round == nil || s.roundObject != o.ID || s.roundRevision != o.Revision {
					return http.StatusConflict
				}
				if q.Action == "leave" {
					s.round = nil
				} else {
					if q.Part < 1 || q.Part > 3 {
						return http.StatusBadRequest
					}
					s.round.Place(domain.AssemblyPart(q.Part))
					if s.round.Snapshot().Phase == domain.AssemblyCompleted {
						s.round = nil
						c.Care(s.key, o.ID)
					}
				}
			default:
				return http.StatusConflict
			}
			return http.StatusAccepted
		}
		if q.Action != o.Action {
			continue
		}
		switch q.Action {
		case "enter":
			for _, m := range c.MarketState.Maps {
				if m.ID == o.ID && workSceneKey(m.Route) == o.ID {
					navigate(m.Route)
					return http.StatusAccepted
				}
			}
		case "plant":
			if !slices.ContainsFunc(v.Seeds, func(seed sceneSeed) bool { return seed.Key == q.Seed }) {
				return http.StatusBadRequest
			}
			c.Plant(o.ID, q.Seed)
		case "water":
			c.Water(o.ID)
		case "harvest":
			c.Harvest(o.ID)
		case "start":
			for _, j := range c.GameStates[s.key].Jobs {
				if j.SlotIndex == o.Slot {
					c.Start(s.key, o.ID, j.JobKey)
					return http.StatusAccepted
				}
			}
			return http.StatusConflict
		case "care":
			c.Care(s.key, o.ID)
		case "claim":
			c.Claim(s.key, o.ID)
		default:
			return http.StatusBadRequest
		}
		return http.StatusAccepted
	}
	return http.StatusConflict
}
