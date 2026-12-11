package service

import (
	"math"
	"math/rand/v2"
	"sort"
)

type GroupRoutingCandidate struct {
	GroupID int64               `json:"group_id"`
	Rate    float64             `json:"rate"`
	TTFT    float64             `json:"ttft_eff"`
	Score   float64             `json:"score"`
	Order   int                 `json:"order"`
	Health  GroupHealthSnapshot `json:"health"`
}
type GroupRoutingStrategy struct {
	Random          func() float64
	DisableSampling bool
}

func (s GroupRoutingStrategy) random() float64 {
	if s.Random != nil {
		return s.Random()
	}
	return rand.Float64()
}

// Order never changes input. Unavailable candidates are retained for executor trace/fallback.
func (s GroupRoutingStrategy) Order(mode string, in []GroupRoutingCandidate, o GroupRoutingOptions, preferred int64) []GroupRoutingCandidate {
	out := append([]GroupRoutingCandidate(nil), in...)
	if mode == "balanced" && o.SpeedWeight == 0 {
		mode = "cost"
	}
	if mode == "balanced" && o.SpeedWeight == 1 {
		mode = "speed"
	}
	for i := range out {
		c := &out[i]
		c.Score = (1-o.SpeedWeight)*math.Log(math.Max(c.Rate, o.RateFloor)) + o.SpeedWeight*math.Log(math.Max(c.TTFT, o.TTFTFloor))
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		switch mode {
		case "cost":
			if a.Rate != b.Rate {
				return a.Rate < b.Rate
			}
			if a.TTFT != b.TTFT {
				return a.TTFT < b.TTFT
			}
		case "speed":
			if a.TTFT != b.TTFT {
				return a.TTFT < b.TTFT
			}
		case "balanced":
			if (a.TTFT > o.TTFTCap) != (b.TTFT > o.TTFTCap) {
				return a.TTFT <= o.TTFTCap
			}
			if a.Score != b.Score {
				return a.Score < b.Score
			}
		}
		return a.Order < b.Order
	})
	if len(out) < 2 {
		return out
	}
	rank := make(map[int64]int, len(out))
	for i, c := range out {
		rank[c.GroupID] = i
	}
	promote := func(i int) {
		if i > 0 {
			chosen := out[i]
			copy(out[1:i+1], out[:i])
			out[0] = chosen
			sort.SliceStable(out[1:], func(a, b int) bool { return rank[out[a+1].GroupID] < rank[out[b+1].GroupID] })
		}
	}
	if mode == "speed" && !s.DisableSampling && s.random() < o.ExplorationRatio {
		indices := []int{}
		for i := 1; i < len(out); i++ {
			if out[i].Health.State == "closed" {
				indices = append(indices, i)
			}
		}
		if len(indices) > 0 {
			promote(indices[min(len(indices)-1, int(s.random()*float64(len(indices))))])
		}
	}
	if mode == "balanced" {
		best := out[0]
		for i, c := range out {
			if c.GroupID == preferred && c.Health.State == "closed" && (c.TTFT > o.TTFTCap) == (best.TTFT > o.TTFTCap) && c.Score-best.Score <= o.HysteresisMargin {
				promote(i)
				break
			}
		}
		eligible := []int{}
		for i, c := range out {
			if c.Health.State == "closed" && (c.TTFT > o.TTFTCap) == (best.TTFT > o.TTFTCap) && c.Score-best.Score <= o.TieBand {
				eligible = append(eligible, i)
			}
		}
		if len(eligible) > 1 && !s.DisableSampling {
			promote(eligible[min(len(eligible)-1, int(s.random()*float64(len(eligible))))])
		}
	}
	return out
}
