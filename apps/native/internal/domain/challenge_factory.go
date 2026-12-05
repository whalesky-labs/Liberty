package domain

type FactoryPart struct {
	Product int `json:"product"`
	Stage   int `json:"stage"`
	Wait    int `json:"wait"`
}
type FactoryTile struct {
	Kind      string        `json:"kind"`
	Direction int           `json:"direction"`
	Parts     []FactoryPart `json:"parts"`
	Blocked   string        `json:"blocked"`
}
type FactoryRound struct {
	Phase     string          `json:"phase"`
	Level     int             `json:"level"`
	Tick      int             `json:"tick"`
	Limit     int             `json:"limit"`
	Budget    int             `json:"budget"`
	Tiles     [30]FactoryTile `json:"tiles"`
	Input     [6]int          `json:"input"`
	Produced  int             `json:"produced"`
	Delivered [2]int          `json:"delivered"`
	Used      int             `json:"used"`
	Score     int             `json:"score"`
}

func NewFactoryRound(level int) *FactoryRound {
	r := &FactoryRound{Phase: "playing", Level: level, Limit: 60 + level*15, Budget: 10 + level*3, Input: [6]int{0, 1, 0, 1, 0, 1}}
	for i := range r.Tiles {
		r.Tiles[i] = FactoryTile{Kind: "empty", Parts: []FactoryPart{}}
	}
	r.Tiles[12].Kind = "source"
	r.Tiles[17].Kind = "exit"
	if level == 1 {
		r.Tiles[15].Kind = "wall"
		r.Input = [6]int{1, 1, 1, 0, 0, 0}
	}
	if level == 2 {
		r.Tiles[21].Kind = "wall"
		r.Input = [6]int{0, 0, 1, 1, 0, 1}
	}
	return r
}
func factoryNext(at, dir int) int {
	next := at + [4]int{1, 6, -1, -6}[dir]
	if next < 0 || next >= 30 || ((dir == 0 || dir == 2) && next/6 != at/6) {
		return -1
	}
	return next
}
func (r *FactoryRound) Apply(action string, target, value int) error {
	if action == "reset" {
		level := r.Level
		tiles := r.Tiles
		*r = *NewFactoryRound(level)
		for i, t := range tiles {
			t.Parts = []FactoryPart{}
			t.Blocked = ""
			r.Tiles[i] = t
			if t.Kind != "empty" && t.Kind != "source" && t.Kind != "exit" && t.Kind != "wall" {
				r.Used++
			}
		}
		return nil
	}
	if r.Phase != "playing" {
		return ErrChallengeAction
	}
	switch action {
	case "belt", "press", "assembler", "splitter", "buffer", "erase", "rotate":
		if r.Tick != 0 || target < 0 || target >= 30 {
			return ErrChallengeAction
		}
		tile := &r.Tiles[target]
		if tile.Kind == "source" || tile.Kind == "exit" || tile.Kind == "wall" {
			return ErrChallengeAction
		}
		if action == "rotate" {
			if tile.Kind == "empty" {
				return ErrChallengeAction
			}
			tile.Direction = (tile.Direction + 1) % 4
			return nil
		}
		if action == "erase" {
			if tile.Kind == "empty" {
				return ErrChallengeAction
			}
			*tile = FactoryTile{Kind: "empty", Parts: []FactoryPart{}}
			r.Used--
			return nil
		}
		if value < 0 || value > 3 {
			return ErrChallengeAction
		}
		count := 0
		for i, t := range r.Tiles {
			if i != target && t.Kind == action {
				count++
			}
		}
		limits := map[string]int{"belt": 12, "press": 1, "assembler": 1, "splitter": 1, "buffer": 1}
		if count >= limits[action] || (tile.Kind == "empty" && r.Used >= r.Budget) {
			return ErrChallengeAction
		}
		if tile.Kind == "empty" {
			r.Used++
		}
		*tile = FactoryTile{Kind: action, Direction: value, Parts: []FactoryPart{}}
	case "step":
		r.step()
	default:
		return ErrChallengeAction
	}
	return nil
}
func (r *FactoryRound) step() {
	r.Tick++
	// Processing precedes transfers. Each part moves at most once per beat;
	// receiving cells are reserved before committing simultaneous movements.
	for i := range r.Tiles {
		t := &r.Tiles[i]
		t.Blocked = ""
		if len(t.Parts) == 0 {
			continue
		}
		p := &t.Parts[0]
		if t.Kind == "press" && p.Stage == 0 {
			p.Wait++
			if p.Wait >= 1 {
				p.Stage = 1
				p.Wait = 0
			}
		}
		if t.Kind == "assembler" && p.Stage == 1 && p.Product == 1 {
			p.Wait++
			if p.Wait >= 2 {
				p.Stage = 2
				p.Wait = 0
			} else {
				t.Blocked = "processing"
			}
		}
	}
	type transfer struct {
		from, to int
		part     FactoryPart
	}
	transfers := []transfer{}
	reserved := [30]int{}
	for i := range r.Tiles {
		t := &r.Tiles[i]
		if len(t.Parts) == 0 {
			continue
		}
		p := t.Parts[0]
		if t.Kind == "assembler" && p.Stage < 2 {
			continue
		}
		dir := t.Direction
		if t.Kind == "splitter" && p.Product == 1 {
			dir = (dir + 1) % 4
		}
		to := factoryNext(i, dir)
		if to < 0 {
			t.Blocked = "noRoute"
			continue
		}
		d := r.Tiles[to]
		capacity := 1
		if d.Kind == "buffer" {
			capacity = 2
		}
		if d.Kind == "empty" || d.Kind == "wall" || d.Kind == "source" {
			t.Blocked = "noRoute"
			continue
		}
		if d.Kind == "press" && p.Stage != 0 || d.Kind == "assembler" && (p.Product != 1 || p.Stage != 1) || d.Kind == "exit" && ((p.Product == 0 && p.Stage != 1) || (p.Product == 1 && p.Stage != 2)) {
			t.Blocked = "wrongStage"
			continue
		}
		if len(d.Parts)+reserved[to] >= capacity {
			t.Blocked = "downstream"
			continue
		}
		reserved[to]++
		transfers = append(transfers, transfer{i, to, p})
	}
	for _, tr := range transfers {
		r.Tiles[tr.from].Parts = r.Tiles[tr.from].Parts[1:]
	}
	for _, tr := range transfers {
		if r.Tiles[tr.to].Kind == "exit" {
			r.Delivered[tr.part.Product]++
		} else {
			r.Tiles[tr.to].Parts = append(r.Tiles[tr.to].Parts, tr.part)
		}
	}
	if r.Produced < 6 && len(r.Tiles[12].Parts) == 0 {
		r.Tiles[12].Parts = append(r.Tiles[12].Parts, FactoryPart{Product: r.Input[r.Produced]})
		r.Produced++
	}
	if r.Delivered == [2]int{3, 3} {
		r.Phase = "completed"
		r.Score = max(0, 200-r.Tick-r.Used)
	} else if r.Tick == r.Limit {
		r.Phase = "failed"
	}
}
