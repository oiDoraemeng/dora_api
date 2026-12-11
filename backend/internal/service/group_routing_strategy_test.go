package service

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestGroupRoutingBalancedExamplesAndEndpoints(t *testing.T) {
	for _, seconds := range []float64{3, 4, 5} {
		for _, weight := range []float64{.3, .5, .7} {
			o := ResolveGroupRoutingOptions(APIKeyGroupRouting{}, "m", true)
			o.SpeedWeight = weight
			candidates := []GroupRoutingCandidate{{GroupID: 1, Rate: .05, TTFT: 5.5}, {GroupID: 2, Rate: .06, TTFT: seconds, Order: 1}}
			out := (GroupRoutingStrategy{DisableSampling: true}).Order("balanced", candidates, o, 0)
			expected := int64(1)
			if seconds == 3 || (seconds == 4 && weight >= .5) || (seconds == 5 && weight == .7) {
				expected = 2
			}
			require.Equal(t, expected, out[0].GroupID, "latency=%v weight=%v", seconds, weight)
		}
	}
}

func TestGroupRoutingTieAndExplorationDistribution(t *testing.T) {
	rng := rand.New(rand.NewPCG(100, 200))
	strategy := GroupRoutingStrategy{Random: rng.Float64}
	o := ResolveGroupRoutingOptions(APIKeyGroupRouting{}, "m", true)
	candidates := []GroupRoutingCandidate{{GroupID: 1, Rate: .05, TTFT: 5, Health: GroupHealthSnapshot{State: "closed"}}, {GroupID: 2, Rate: .05, TTFT: 5, Order: 1, Health: GroupHealthSnapshot{State: "closed"}}}
	selected := 0
	for i := 0; i < 10000; i++ {
		if strategy.Order("balanced", candidates, o, 0)[0].GroupID == 2 {
			selected++
		}
	}
	require.InDelta(t, 5000, selected, 250)
	candidates[1].TTFT = 20
	selected = 0
	for i := 0; i < 10000; i++ {
		if strategy.Order("speed", candidates, o, 0)[0].GroupID == 2 {
			selected++
		}
	}
	require.InDelta(t, 500, selected, 100)
	for _, weight := range []float64{0, 1} {
		o.SpeedWeight = weight
		mode := "cost"
		if weight == 1 {
			mode = "speed"
		}
		a := GroupRoutingStrategy{Random: func() float64 { return 0 }}
		require.Equal(t, a.Order(mode, candidates, o, 0), a.Order("balanced", candidates, o, 0))
	}
}

func TestGroupRoutingBalancedHysteresisAndPenalty(t *testing.T) {
	cfg := (config.GroupRoutingHealthConfig{}).WithDefaults()
	o := ResolveGroupRoutingOptions(APIKeyGroupRouting{}, "m", true)
	o.TieBand = 0
	candidates := []GroupRoutingCandidate{{GroupID: 1, Rate: .05, TTFT: 5.5, Health: GroupHealthSnapshot{State: "closed"}}, {GroupID: 2, Rate: .06, TTFT: 5, Order: 1, Health: GroupHealthSnapshot{State: "closed"}}}
	strategy := GroupRoutingStrategy{DisableSampling: true}
	require.Equal(t, int64(2), strategy.Order("balanced", candidates, o, 2)[0].GroupID)
	candidates[1].TTFT = 8
	require.Equal(t, int64(1), strategy.Order("balanced", candidates, o, 2)[0].GroupID)
	now := time.Now()
	record := GroupHealthRecord{Mean: 1}
	for i := 0; i < 20; i++ {
		record.Samples = append(record.Samples, GroupHealthSample{At: now.UnixMilli(), Seconds: 1, Failed: i < 10})
	}
	candidates[0].TTFT = summarizeGroupHealth(record, now, cfg, o).EffectiveTTFT
	require.Equal(t, int64(2), strategy.Order("balanced", candidates, o, 0)[0].GroupID)
	candidates[0].Rate = 0
	out := strategy.Order("balanced", candidates, o, 0)
	require.False(t, math.IsNaN(out[0].Score))
	require.False(t, math.IsInf(out[0].Score, 0))
	require.Equal(t, int64(2), out[0].GroupID)
}
