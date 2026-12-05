package domain

import (
	"encoding/json"
	"reflect"
	"testing"
)

func challengeDo(t *testing.T, r *ChallengeRound, action string, target, value int) {
	t.Helper()
	if err := r.Apply(ChallengeAction{action, target, value}); err != nil {
		t.Fatalf("%s %d %d: %v", action, target, value, err)
	}
}
func TestChallengeFarmAllOrdersAndDeadline(t *testing.T) {
	for level := range 3 {
		r, _ := NewChallengeRound("farm", level)
		if level == 1 {
			for i := range 3 {
				challengeDo(t, r, "plant", i, i)
			}
			challengeDo(t, r, "endDay", 0, 0)
			challengeDo(t, r, "harvest", 0, 0)
			challengeDo(t, r, "deliver", 0, 0)
			challengeDo(t, r, "water", 0, 0)
			challengeDo(t, r, "endDay", 0, 0)
			challengeDo(t, r, "harvest", 1, 0)
			challengeDo(t, r, "deliver", 1, 0)
			challengeDo(t, r, "endDay", 0, 0)
			challengeDo(t, r, "harvest", 2, 0)
			challengeDo(t, r, "deliver", 2, 0)
		} else {
			challengeDo(t, r, "plant", 0, 0)
			challengeDo(t, r, "plant", 1, 1)
			challengeDo(t, r, "water", 0, 0)
			challengeDo(t, r, "endDay", 0, 0)
			challengeDo(t, r, "harvest", 0, 0)
			challengeDo(t, r, "deliver", 0, 0)
			challengeDo(t, r, "plant", 0, 2)
			if level == 0 {
				challengeDo(t, r, "water", 0, 0)
			}
			challengeDo(t, r, "endDay", 0, 0)
			challengeDo(t, r, "harvest", 1, 0)
			challengeDo(t, r, "deliver", 1, 0)
			challengeDo(t, r, "water", 0, 0)
			challengeDo(t, r, "endDay", 0, 0)
			challengeDo(t, r, "water", 0, 0)
			challengeDo(t, r, "endDay", 0, 0)
			challengeDo(t, r, "harvest", 0, 0)
			challengeDo(t, r, "deliver", 2, 0)
		}
		for r.garden.Day < 6 {
			challengeDo(t, r, "endDay", 0, 0)
		}
		challengeDo(t, r, "endDay", 0, 0)
		if s := r.Snapshot(); s.Phase != "completed" || s.Score != 15 || s.Garden.Delivered != 3 {
			t.Fatalf("level %d: %+v", level, s.Garden)
		}
	}
	r, _ := NewChallengeRound("farm", 0)
	for range 3 {
		challengeDo(t, r, "endDay", 0, 0)
	}
	if r.garden.Orders[0].Status != "missed" {
		t.Fatal("deadline slipped")
	}
	before, _ := json.Marshal(r.Snapshot())
	if r.Apply(ChallengeAction{"harvest", 0, 0}) == nil {
		t.Fatal("empty harvest")
	}
	after, _ := json.Marshal(r.Snapshot())
	if string(before) != string(after) {
		t.Fatal("invalid action mutated state")
	}
}
func TestChallengeStoreServiceOrderChangesOutcome(t *testing.T) {
	makeRound := func() *ShopRound {
		r := NewShopRound(0)
		r.Phase = "playing"
		r.Stock = [3]int{3, 3, 0}
		for i := range r.Customers {
			r.Customers[i].Arrival = 100 + i
		}
		r.Customers[0] = ShopCustomer{ID: 0, Patience: 5, Wants: [3]int{2, 0, 0}, Status: "waiting"}
		r.Customers[1] = ShopCustomer{ID: 1, Patience: 2, Wants: [3]int{0, 1, 0}, Status: "waiting"}
		return r
	}
	fast := makeRound()
	slow := makeRound()
	for _, step := range []struct {
		action        string
		target, value int
	}{{"pack", 1, 1}, {"checkout", 1, 0}, {"pack", 0, 0}, {"pack", 0, 0}, {"checkout", 0, 0}} {
		if err := fast.Apply(step.action, step.target, step.value); err != nil {
			t.Fatal(err)
		}
	}
	for _, step := range []struct {
		action        string
		target, value int
	}{{"pack", 0, 0}, {"pack", 0, 0}, {"checkout", 0, 0}} {
		if err := slow.Apply(step.action, step.target, step.value); err != nil {
			t.Fatal(err)
		}
	}
	if fast.Served != 2 || fast.Lost != 0 || slow.Served != 1 || slow.Lost != 1 {
		t.Fatal("order has no consequence", fast, slow)
	}
}
func TestChallengeStoreAllSchedulesCanServeEight(t *testing.T) {
	for level := range 3 {
		r := NewShopRound(level)
		if err := r.Apply("open", 0, 0); err != nil {
			t.Fatal(err)
		}
		for step := 0; step < 150 && r.Phase == "playing"; step++ {
			customer := -1
			for i, c := range r.Customers {
				if c.Status == "waiting" {
					customer = i
					break
				}
			}
			var err error
			if customer < 0 {
				err = r.Apply("wait", 0, 0)
			} else {
				c := r.Customers[customer]
				item := -1
				for i, n := range c.Wants {
					if c.Packed[i] < n {
						item = i
						break
					}
				}
				if item < 0 {
					err = r.Apply("checkout", customer, 0)
				} else if r.Stock[item] == 0 {
					err = r.Apply("restock", item, 0)
				} else {
					err = r.Apply("pack", customer, item)
				}
			}
			if err != nil {
				t.Fatalf("level %d beat %d: %v", level, r.Beat, err)
			}
		}
		if r.Phase != "completed" || r.Served != 8 {
			t.Fatalf("schedule %d not solvable by baseline: %+v", level, r)
		}
	}
}
func factoryLayout(t *testing.T, r *ChallengeRound) {
	t.Helper()
	for _, v := range []struct {
		kind    string
		at, dir int
	}{{"press", 13, 0}, {"splitter", 14, 0}, {"assembler", 20, 0}, {"belt", 26, 0}, {"belt", 27, 0}, {"belt", 28, 0}, {"belt", 29, 3}, {"belt", 23, 3}, {"belt", 16, 0}} {
		challengeDo(t, r, v.kind, v.at, v.dir)
	}
	// B leaves the splitter down, then the assembler down to a return lane.
	challengeDo(t, r, "rotate", 20, 0)
	if r.level == 1 {
		challengeDo(t, r, "rotate", 14, 0)
		challengeDo(t, r, "rotate", 14, 0)
		challengeDo(t, r, "rotate", 14, 0)
		// A up from splitter; B right would hit the wall, so use an alternate layout below.
		challengeDo(t, r, "rotate", 14, 0)
		// For wall level route A north first using a belt detour; splitter stays at 8.
		challengeDo(t, r, "erase", 14, 0)
		challengeDo(t, r, "belt", 14, 3)
		challengeDo(t, r, "splitter", 8, 0)
		challengeDo(t, r, "belt", 9, 0)
		challengeDo(t, r, "belt", 10, 1)
		// B down from splitter reaches belt 14 then loops. Instead put assembler 14.
		challengeDo(t, r, "erase", 20, 0)
		challengeDo(t, r, "assembler", 14, 1)
		challengeDo(t, r, "belt", 20, 1)
		// Send press north to 7, then east into splitter 8.
		challengeDo(t, r, "rotate", 13, 0)
		challengeDo(t, r, "rotate", 13, 0)
		challengeDo(t, r, "rotate", 13, 0)
		challengeDo(t, r, "belt", 7, 0)
	} else {
		challengeDo(t, r, "belt", 15, 0)
	}
}
func TestChallengeFactoryLayoutsSolveAndConserveParts(t *testing.T) {
	for level := range 3 {
		r, _ := NewChallengeRound("factory", level)
		factoryLayout(t, r)
		for range 100 {
			if ChallengeEnded(r.Snapshot().Phase) {
				break
			}
			challengeDo(t, r, "step", 0, 0)
			held := 0
			for _, tile := range r.factory.Tiles {
				held += len(tile.Parts)
			}
			if held+r.factory.Delivered[0]+r.factory.Delivered[1] != r.factory.Produced {
				t.Fatal("part conservation")
			}
		}
		if r.factory.Phase != "completed" {
			t.Fatalf("level %d failed: %+v", level, r.factory)
		}
	}
}
func TestChallengeReplayPauseAndInvalidActions(t *testing.T) {
	for _, key := range []string{"mine", "factory", "farm", "convenience-store"} {
		actions := []ChallengeAction{{"pause", 0, 0}, {"resume", 0, 0}, {"abandon", 0, 0}}
		save := ChallengeSave{RulesVersion: 1, Key: key, Level: 0, Actions: actions}
		a, e := ReplayChallenge(save)
		if e != nil {
			t.Fatal(e)
		}
		b, e := ReplayChallenge(save)
		if e != nil || !reflect.DeepEqual(a.Snapshot(), b.Snapshot()) {
			t.Fatal("replay drift")
		}
		if a.Apply(ChallengeAction{"pause", 0, 0}) == nil {
			t.Fatal("ended accepted input")
		}
	}
}

func TestChallengeSnapshotsDoNotMutateRules(t *testing.T) {
	shop, _ := NewChallengeRound("convenience-store", 0)
	shop.Snapshot().Shop.Customers[0].Patience = 0
	if shop.shop.Customers[0].Patience == 0 {
		t.Fatal("customer snapshot aliases rules")
	}
	garden, _ := NewChallengeRound("farm", 0)
	garden.Snapshot().Garden.Labor = 0
	if garden.garden.Labor != 3 {
		t.Fatal("garden snapshot aliases rules")
	}
	factory, _ := NewChallengeRound("factory", 0)
	challengeDo(t, factory, "step", 0, 0)
	factory.Snapshot().Factory.Tiles[12].Parts[0].Stage = 2
	if factory.factory.Tiles[12].Parts[0].Stage != 0 {
		t.Fatal("factory snapshot aliases rules")
	}
}
