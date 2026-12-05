package domain

import (
	"reflect"
	"testing"
)

func mineDo(t *testing.T, r *MineRound, action string, cell int) {
	t.Helper()
	if err := r.Apply(action, cell); err != nil {
		t.Fatalf("%s at %d: %v", action, cell, err)
	}
}
func collectMineContract(t *testing.T, r *MineRound) {
	t.Helper()
	for _, step := range []struct {
		action string
		cell   int
	}{
		{"move", 38}, {"move", 37}, {"mine", 30}, {"takeCopper", 30},
		{"move", 38}, {"move", 39}, {"mine", 32}, {"takeCopper", 32},
		{"move", 38}, {"move", 45},
	} {
		mineDo(t, r, step.action, step.cell)
	}
}
func TestMineEveryLayoutHasSolvableContractAndDifferentExploration(t *testing.T) {
	for level := range 3 {
		r, err := NewMineRound(level)
		if err != nil {
			t.Fatal(err)
		}
		collectMineContract(t, r)
		s := r.Snapshot()
		if s.Energy != 10 || s.ReturnCost != 0 || s.Load != 2 || s.Score != 0 {
			t.Fatalf("unexpected unbanked haul: %+v", s)
		}
		mineDo(t, r, "extract", 0)
		s = r.Snapshot()
		if !s.Contract || s.Score != 10 || s.Phase != "returned" {
			t.Fatalf("bad settlement: %+v", s)
		}
		if r.Apply("extract", 0) == nil || r.Apply("move", 38) == nil {
			t.Fatal("settled round accepted action")
		}
	}
	if mineLayouts[0] == mineLayouts[1] || mineLayouts[1] == mineLayouts[2] {
		t.Fatal("layouts repeat")
	}
}
func TestMineRejectsInvalidActionsWithoutMutationAndHidesFog(t *testing.T) {
	r, _ := NewMineRound(0)
	for _, step := range []struct {
		action string
		cell   int
	}{{"move", -1}, {"move", 49}, {"move", 0}, {"mine", 30}, {"takeCopper", 30}, {"dropCrystal", 45}, {"unknown", 45}, {"resume", 45}} {
		before := r.Snapshot()
		if r.Apply(step.action, step.cell) == nil || !reflect.DeepEqual(before, r.Snapshot()) {
			t.Fatal("invalid action changed round", step)
		}
	}
	s := r.Snapshot()
	if s.Cells[30].Kind != "unknown" || s.Cells[30].Copper != 0 || s.Cells[38].Kind != "floor" {
		t.Fatal("fog leaked or exit is inaccessible")
	}
	s.Cells[38].Kind = "crystal"
	if r.Snapshot().Cells[38].Kind != "floor" {
		t.Fatal("snapshot mutated rule state")
	}
	if _, err := NewMineRound(3); err == nil {
		t.Fatal("invalid level accepted")
	}
}
func TestMinePauseExhaustionAndExactReturn(t *testing.T) {
	r, _ := NewMineRound(0)
	mineDo(t, r, "move", 38)
	r.Pause()
	before := r.Snapshot()
	if r.Apply("move", 45) == nil || !reflect.DeepEqual(before, r.Snapshot()) {
		t.Fatal("paused move")
	}
	mineDo(t, r, "resume", 0)
	for range 8 {
		mineDo(t, r, "move", 45)
		mineDo(t, r, "move", 38)
	}
	if s := r.Snapshot(); s.Energy != 1 || s.ReturnCost != 1 {
		t.Fatal("return budget", s)
	}
	mineDo(t, r, "move", 45)
	mineDo(t, r, "extract", 0)
	if r.Snapshot().Phase != "returned" {
		t.Fatal("exact budget return failed")
	}
	r, _ = NewMineRound(0)
	for range 8 {
		mineDo(t, r, "move", 38)
		mineDo(t, r, "move", 45)
	}
	mineDo(t, r, "move", 38)
	mineDo(t, r, "move", 37)
	if s := r.Snapshot(); s.Phase != "exhausted" || s.Score != 0 || r.Apply("move", 38) == nil {
		t.Fatal("exhaustion not final", s)
	}
}
func TestMinePackDropScanAndHardRockBudget(t *testing.T) {
	r, _ := NewMineRound(0)
	collectMineContract(t, r)
	mineDo(t, r, "move", 38)
	mineDo(t, r, "move", 37)
	mineDo(t, r, "scan", 30)
	if r.Snapshot().Cells[23].Kind != "floor" || r.Snapshot().Energy != 7 {
		t.Fatal("scan did not reveal or spend")
	}
	// A known local loose deposit isolates pack accounting from layout design.
	r.cells[37].crystal = 2
	mineDo(t, r, "takeCrystal", 37)
	before := r.Snapshot()
	if r.Apply("takeCrystal", 37) == nil || !reflect.DeepEqual(before, r.Snapshot()) {
		t.Fatal("pack overflow")
	}
	mineDo(t, r, "dropCrystal", 37)
	if s := r.Snapshot(); s.Load != 2 || s.Cells[37].Crystal != 2 || s.Energy != 7 {
		t.Fatal("drop lost ore or refunded energy", s)
	}
	mineDo(t, r, "move", 30)
	mineDo(t, r, "mine", 29)
	if r.Snapshot().Energy != 4 || r.Snapshot().Cells[29].Kind != "floor" {
		t.Fatal("hard rock cost")
	}
}

func TestMinePlannedDetourImprovesHaulWithinBudget(t *testing.T) {
	r, _ := NewMineRound(0)
	for _, step := range []struct {
		action string
		cell   int
	}{
		{"move", 38}, {"move", 37}, {"mine", 30}, {"takeCopper", 30},
		{"move", 38}, {"move", 39}, {"mine", 32}, {"takeCopper", 32},
		{"move", 32}, {"move", 25}, {"move", 18}, {"mine", 19}, {"takeCrystal", 19},
		{"move", 25}, {"move", 32}, {"move", 39}, {"move", 38}, {"move", 45}, {"extract", 45},
	} {
		mineDo(t, r, step.action, step.cell)
	}
	s := r.Snapshot()
	if s.Score != 16 || s.Load != 4 || !s.Contract || s.Energy != 3 {
		t.Fatalf("planned detour failed: %+v", s)
	}
}
