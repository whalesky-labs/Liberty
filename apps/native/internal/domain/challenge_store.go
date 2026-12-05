package domain

// ShopRound advances only when the player commits an action. Queue scheduling,
// inventory and patience share the same deterministic beat clock.
type ShopCustomer struct {
	ID       int    `json:"id"`
	Arrival  int    `json:"arrival"`
	Patience int    `json:"patience"`
	Wants    [3]int `json:"wants"`
	Packed   [3]int `json:"packed"`
	Status   string `json:"status"`
}
type ShopRound struct {
	Phase     string         `json:"phase"`
	Level     int            `json:"level"`
	Beat      int            `json:"beat"`
	Stock     [3]int         `json:"stock"`
	Customers []ShopCustomer `json:"customers"`
	Served    int            `json:"served"`
	Lost      int            `json:"lost"`
	Score     int            `json:"score"`
	Restocks  int            `json:"restocks"`
	Last      string         `json:"last"`
}

func NewShopRound(level int) *ShopRound {
	r := &ShopRound{Phase: "setup", Level: level, Stock: [3]int{2, 2, 2}, Customers: make([]ShopCustomer, 8)}
	for i := range 8 {
		c := ShopCustomer{ID: i, Arrival: i * 5, Patience: 10, Status: "upcoming"}
		c.Wants[(i+level)%3] = 1
		if level == 1 || (level == 2 && i%2 == 0) {
			c.Wants[(i+1)%3]++
			c.Patience = 12
		}
		if level == 2 {
			c.Arrival = i * 4
			c.Wants = [3]int{}
			c.Wants[(i/3)%3] = 1
			if i%2 == 0 {
				c.Wants[(i/3)%3]++
			}
		}
		r.Customers[i] = c
	}
	return r
}
func shopCount(a [3]int) int { return a[0] + a[1] + a[2] }
func (r *ShopRound) arrive() {
	queue := 0
	for _, c := range r.Customers {
		if c.Status == "waiting" {
			queue++
		}
	}
	for i := range r.Customers {
		c := &r.Customers[i]
		if c.Status == "upcoming" && c.Arrival <= r.Beat {
			if queue == 3 {
				c.Status = "lost"
				r.Lost++
				r.Last = "queueFull"
			} else {
				c.Status = "waiting"
				queue++
			}
		}
	}
}
func (r *ShopRound) advance(beats int, finish func()) {
	for n := 0; n < beats; n++ {
		r.Beat++
		if n == beats-1 && finish != nil {
			finish()
		}
		for i := range r.Customers {
			c := &r.Customers[i]
			if c.Status != "waiting" {
				continue
			}
			c.Patience--
			if c.Patience == 0 {
				c.Status = "lost"
				r.Lost++
				r.Last = "patience"
				for item, count := range c.Packed {
					r.Stock[item] += min(count, 6-shopCount(r.Stock))
				}
				c.Packed = [3]int{}
			}
		}
		r.arrive()
	}
	if r.Served+r.Lost == 8 {
		r.Phase = "completed"
	}
}
func (r *ShopRound) Apply(action string, target, value int) error {
	if r.Phase == "setup" {
		switch action {
		case "stock":
			if target < 0 || target > 2 || value < 0 || value > 6 {
				return ErrChallengeAction
			}
			s := r.Stock
			s[target] = value
			if shopCount(s) > 6 {
				return ErrChallengeAction
			}
			r.Stock = s
		case "open":
			r.Phase = "playing"
			r.arrive()
		default:
			return ErrChallengeAction
		}
		return nil
	}
	if r.Phase != "playing" {
		return ErrChallengeAction
	}
	switch action {
	case "wait":
		r.advance(1, nil)
	case "restock":
		if target < 0 || target > 2 || shopCount(r.Stock) >= 6 {
			return ErrChallengeAction
		}
		r.Restocks++
		r.advance(3, func() { r.Stock[target] += min(3, 6-shopCount(r.Stock)) })
	case "pack", "checkout":
		if target < 0 || target >= 8 {
			return ErrChallengeAction
		}
		c := &r.Customers[target]
		if c.Status != "waiting" {
			return ErrChallengeAction
		}
		if action == "checkout" {
			if c.Packed != c.Wants {
				return ErrChallengeAction
			}
			r.advance(1, func() {
				c.Status = "served"
				r.Served++
				r.Score += 2 + 2*shopCount(c.Wants)
				c.Packed = [3]int{}
				r.Last = "served"
			})
		} else {
			if value < 0 || value > 2 || r.Stock[value] == 0 || c.Packed[value] >= c.Wants[value] {
				return ErrChallengeAction
			}
			trays := 0
			for _, other := range r.Customers {
				if other.Status == "waiting" && shopCount(other.Packed) > 0 {
					trays++
				}
			}
			if shopCount(c.Packed) == 0 && trays >= 2 {
				return ErrChallengeAction
			}
			r.advance(1, func() { r.Stock[value]--; c.Packed[value]++ })
		}
	default:
		return ErrChallengeAction
	}
	return nil
}
