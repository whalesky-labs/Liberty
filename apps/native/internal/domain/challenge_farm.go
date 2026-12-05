package domain

type GardenPlot struct {
	Crop     int `json:"crop"`
	Growth   int `json:"growth"`
	Needed   int `json:"needed"`
	Previous int `json:"previous"`
}
type GardenOrder struct {
	Crop   int    `json:"crop"`
	Due    int    `json:"due"`
	Status string `json:"status"`
}
type GardenRound struct {
	Phase     string         `json:"phase"`
	Level     int            `json:"level"`
	Day       int            `json:"day"`
	Labor     int            `json:"labor"`
	Watered   bool           `json:"watered"`
	Weather   [6]bool        `json:"weather"`
	Plots     [3]GardenPlot  `json:"plots"`
	Inventory [3]int         `json:"inventory"`
	Orders    [3]GardenOrder `json:"orders"`
	Score     int            `json:"score"`
	Delivered int            `json:"delivered"`
	Last      string         `json:"last"`
}

func NewGardenRound(level int) *GardenRound {
	r := &GardenRound{Phase: "playing", Level: level, Day: 1, Labor: 3}
	for i := range r.Plots {
		r.Plots[i] = GardenPlot{Crop: -1, Previous: -1}
	}
	due := [3]int{3, 4, 6}
	if level == 1 {
		r.Weather = [6]bool{true, false, true, false, false, true}
		due = [3]int{2, 3, 4}
	}
	if level == 2 {
		r.Weather = [6]bool{false, true, false, false, true, false}
		due = [3]int{3, 4, 5}
	}
	for i := range r.Orders {
		r.Orders[i] = GardenOrder{Crop: i, Due: due[i], Status: "open"}
	}
	return r
}
func (r *GardenRound) Apply(action string, target, value int) error {
	if r.Phase != "playing" {
		return ErrChallengeAction
	}
	switch action {
	case "plant":
		if target < 0 || target >= 3 || value < 0 || value >= 3 || r.Labor == 0 || r.Plots[target].Crop != -1 {
			return ErrChallengeAction
		}
		p := &r.Plots[target]
		p.Crop = value
		p.Growth = 0
		p.Needed = value + 1
		if r.Level == 2 && p.Previous == value {
			p.Needed++
		}
		r.Labor--
	case "harvest":
		if target < 0 || target >= 3 || r.Labor == 0 {
			return ErrChallengeAction
		}
		p := &r.Plots[target]
		if p.Crop < 0 || p.Growth < p.Needed {
			return ErrChallengeAction
		}
		r.Inventory[p.Crop]++
		p.Previous = p.Crop
		p.Crop = -1
		p.Growth = 0
		p.Needed = 0
		r.Labor--
	case "water":
		if r.Labor == 0 || r.Watered || r.Weather[r.Day-1] {
			return ErrChallengeAction
		}
		r.Watered = true
		r.Labor--
	case "deliver":
		if target < 0 || target >= 3 {
			return ErrChallengeAction
		}
		o := &r.Orders[target]
		if o.Status != "open" || r.Inventory[o.Crop] == 0 {
			return ErrChallengeAction
		}
		r.Inventory[o.Crop]--
		o.Status = "delivered"
		r.Delivered++
		r.Score += 5
		r.Last = "delivered"
	case "endDay":
		for i := range r.Orders {
			o := &r.Orders[i]
			if o.Status == "open" && o.Due == r.Day {
				o.Status = "missed"
				r.Last = "deadline"
			}
		}
		if r.Day == 6 {
			r.Phase = "completed"
			r.Score += shopCount(r.Inventory)
			return nil
		}
		if r.Watered || r.Weather[r.Day-1] {
			for i := range r.Plots {
				p := &r.Plots[i]
				if p.Crop >= 0 && p.Growth < p.Needed {
					p.Growth++
				}
			}
		}
		r.Day++
		r.Labor = 3
		r.Watered = false
	default:
		return ErrChallengeAction
	}
	return nil
}
