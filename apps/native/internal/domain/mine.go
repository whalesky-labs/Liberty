package domain

import "errors"

const MineSize = 7
const MineCapacity = 4
const MineRulesVersion = 1

var ErrMineAction = errors.New("mine_action_unavailable")

// MineRound is a bounded, turn-based practice. It never touches the pet economy.
type MineRound struct {
	level, position, energy, copper, crystal, spent, moves, scans int
	phase                                                         string
	cells                                                         [MineSize * MineSize]mineCell
}
type mineCell struct {
	kind            string
	seen            bool
	copper, crystal int
}
type MineCell struct {
	Index   int    `json:"index"`
	Kind    string `json:"kind"`
	Copper  int    `json:"copper"`
	Crystal int    `json:"crystal"`
}
type MineSnapshot struct {
	RulesVersion int        `json:"rulesVersion"`
	Level        int        `json:"level"`
	Phase        string     `json:"phase"`
	Position     int        `json:"position"`
	Energy       int        `json:"energy"`
	Copper       int        `json:"copper"`
	Crystal      int        `json:"crystal"`
	Load         int        `json:"load"`
	ReturnCost   int        `json:"returnCost"`
	Score        int        `json:"score"`
	Contract     bool       `json:"contract"`
	Spent        int        `json:"spent"`
	Moves        int        `json:"moves"`
	Scans        int        `json:"scans"`
	Cells        []MineCell `json:"cells"`
}

// All three layouts have a known copper route; extra ore competes for energy
// and pack space. Coordinates are stable so a failed expedition is replayable.
var mineLayouts = [3][7]string{
	{"##gg###", "#r..Cr#", "#c.r.g#", "#..r..#", "#rc.cr#", "##...##", "###E###"},
	{"###g###", "#c...g#", "#rCrCr#", "#..r..#", "#rc.cr#", "##...##", "###E###"},
	{"##ggg##", "#r...r#", "#cCrCc#", "#.....#", "#rc.cr#", "##...##", "###E###"},
}

func NewMineRound(level int) (*MineRound, error) {
	if level < 0 || level >= len(mineLayouts) {
		return nil, ErrMineAction
	}
	r := &MineRound{level: level, position: 45, energy: 18, phase: "playing"}
	kinds := map[byte]string{'#': "wall", '.': "floor", 'E': "entrance", 'r': "rock", 'c': "copper", 'C': "hardCopper", 'g': "crystal"}
	for y, row := range mineLayouts[level] {
		for x := range MineSize {
			r.cells[y*MineSize+x].kind = kinds[row[x]]
		}
	}
	r.reveal(r.position)
	return r, nil
}
func mineAdjacent(a, b int) bool {
	if a < 0 || b < 0 || a >= 49 || b >= 49 {
		return false
	}
	dx, dy := a%7-b%7, a/7-b/7
	return dx*dx+dy*dy == 1
}
func (r *MineRound) reveal(at int) {
	for i := range r.cells {
		if i == at || mineAdjacent(at, i) {
			r.cells[i].seen = true
		}
	}
}
func (r *MineRound) Pause() {
	if r.phase == "playing" {
		r.phase = "paused"
	}
}
func (r *MineRound) Apply(action string, at int) error {
	if action == "resume" && r.phase == "paused" {
		r.phase = "playing"
		return nil
	}
	if action == "abandon" && (r.phase == "playing" || r.phase == "paused") {
		r.phase = "abandoned"
		return nil
	}
	if r.phase != "playing" {
		return ErrMineAction
	}
	if action == "pause" {
		r.Pause()
		return nil
	}
	if action == "extract" {
		if r.position != 45 {
			return ErrMineAction
		}
		r.phase = "returned"
		return nil
	}
	if at < 0 || at >= len(r.cells) {
		return ErrMineAction
	}
	c := &r.cells[at]
	adjacent := mineAdjacent(r.position, at)
	cost := 0
	switch action {
	case "move":
		if !adjacent || !c.seen || (c.kind != "floor" && c.kind != "entrance") || r.energy < 1 {
			return ErrMineAction
		}
		cost = 1
		r.moves++
		r.position = at
		r.reveal(at)
	case "mine":
		if !adjacent || !c.seen {
			return ErrMineAction
		}
		switch c.kind {
		case "copper", "crystal":
			cost = 1
		case "hardCopper", "rock":
			cost = 2
		default:
			return ErrMineAction
		}
		if r.energy < cost {
			return ErrMineAction
		}
		if c.kind == "copper" || c.kind == "hardCopper" {
			c.copper++
		}
		if c.kind == "crystal" {
			c.crystal++
		}
		c.kind = "floor"
	case "scan":
		if !adjacent || r.energy < 1 {
			return ErrMineAction
		}
		unknown := false
		for i := range r.cells {
			if (i == at || mineAdjacent(at, i)) && !r.cells[i].seen {
				unknown = true
			}
		}
		if !unknown {
			return ErrMineAction
		}
		cost = 1
		r.scans++
		r.reveal(at)
	case "takeCopper", "takeCrystal":
		if (!adjacent && at != r.position) || !c.seen {
			return ErrMineAction
		}
		if action == "takeCopper" {
			if c.copper == 0 || r.copper+2*r.crystal+1 > MineCapacity {
				return ErrMineAction
			}
			c.copper--
			r.copper++
		} else {
			if c.crystal == 0 || r.copper+2*r.crystal+2 > MineCapacity {
				return ErrMineAction
			}
			c.crystal--
			r.crystal++
		}
	case "dropCopper", "dropCrystal":
		if at != r.position {
			return ErrMineAction
		}
		if action == "dropCopper" {
			if r.copper == 0 {
				return ErrMineAction
			}
			r.copper--
			c.copper++
		} else {
			if r.crystal == 0 {
				return ErrMineAction
			}
			r.crystal--
			c.crystal++
		}
	default:
		return ErrMineAction
	}
	r.energy -= cost
	r.spent += cost
	if r.energy == 0 && r.position != 45 {
		r.phase = "exhausted"
	}
	return nil
}
func (r *MineRound) returnCost() int {
	distance := map[int]int{r.position: 0}
	queue := []int{r.position}
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		if at == 45 {
			return distance[at]
		}
		for i, c := range r.cells {
			if _, visited := distance[i]; !visited && c.seen && mineAdjacent(at, i) && (c.kind == "floor" || c.kind == "entrance") {
				distance[i] = distance[at] + 1
				queue = append(queue, i)
			}
		}
	}
	return -1
}
func (r *MineRound) Snapshot() MineSnapshot {
	s := MineSnapshot{RulesVersion: MineRulesVersion, Level: r.level, Phase: r.phase, Position: r.position, Energy: r.energy, Copper: r.copper, Crystal: r.crystal, Load: r.copper + 2*r.crystal, ReturnCost: r.returnCost(), Spent: r.spent, Moves: r.moves, Scans: r.scans, Cells: make([]MineCell, len(r.cells))}
	if r.phase == "returned" {
		s.Score = 2*r.copper + 6*r.crystal
		s.Contract = r.copper >= 2
		if s.Contract {
			s.Score += 6
		}
	}
	for i, c := range r.cells {
		s.Cells[i] = MineCell{Index: i, Kind: "unknown"}
		if c.seen {
			s.Cells[i] = MineCell{Index: i, Kind: c.kind, Copper: c.copper, Crystal: c.crystal}
		}
	}
	return s
}
