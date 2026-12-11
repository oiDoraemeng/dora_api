package service

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestGroupRoutingOnlyUserWaitAndPreferenceOverrideSystemPolicy(t *testing.T) {
	wait, weight, custom := 90., .3, 900.
	switches := 10
	routing := APIKeyGroupRouting{Mode: "balanced", Params: domain.GroupRoutingParams{
		FirstTokenTimeout: &wait, SpeedWeight: &weight, TotalTimeout: &custom, Deadline: &custom,
		RateFloor: &custom, TieBand: &custom, ExplorationRatio: &custom, MaxSwitches: &switches,
		Keepalive: true, ModelTimeouts: map[string]float64{"m": 1000},
	}}
	stream := ResolveGroupRoutingOptions(routing, "m", true)
	require.Equal(t, 90*time.Second, stream.FirstTokenTimeout)
	require.Equal(t, 300*time.Second, stream.TotalTimeout)
	require.Equal(t, 120*time.Second, stream.Deadline)
	require.Equal(t, .3, stream.SpeedWeight)
	require.Equal(t, .01, stream.RateFloor)
	require.Equal(t, .05, stream.TieBand)
	require.Equal(t, .05, stream.ExplorationRatio)
	require.Equal(t, 2, stream.MaxSwitches)
	require.False(t, stream.Keepalive)
	nonStream := ResolveGroupRoutingOptions(routing, "m", false)
	require.Zero(t, nonStream.FirstTokenTimeout)
	require.Equal(t, 300*time.Second, nonStream.TotalTimeout)
	require.Equal(t, 300*time.Second, nonStream.Deadline)
	stored, err := normalizeAPIKeyGroupRouting(&routing, []int64{1, 2})
	require.NoError(t, err)
	require.Equal(t, domain.GroupRoutingParams{FirstTokenTimeout: &wait, SpeedWeight: &weight}, stored.Params)
}

func TestGroupRoutingSelectedRatesAreAcceptedBySmartKeys(t *testing.T) {
	cap := .1
	svc := &APIKeyService{}
	key := &APIKey{GroupRouting: APIKeyGroupRouting{Mode: "balanced"}, MaxRateMultiplier: &cap}
	rate, err := svc.ResolveRoutingRate(context.Background(), key, &Group{ID: 1, RateMultiplier: .8}, time.Now())
	require.NoError(t, err)
	require.Equal(t, .8, rate, "obsolete hidden caps must not exclude explicitly selected groups")
}

func TestGroupRoutingContentEvents(t *testing.T) {
	for _, payload := range []string{`{"type":"message_start"}`, `{"type":"ping"}`, `{"type":"content_block_delta","delta":{"type":"text_delta","text":""}}`, `{"choices":[{"delta":{"role":"assistant"}}]}`} {
		require.False(t, GroupRoutingContentEvent([]byte("data: "+payload+"\n\n")), payload)
	}
	for _, payload := range []string{`{"type":"content_block_delta","delta":{"type":"thinking_delta","thinking":"hmm"}}`, `{"type":"response.output_text.delta","delta":"Hi"}`, `{"choices":[{"delta":{"content":"hello"}}]}`, `{"candidates":[{"content":{"parts":[{"text":"hello"}]}}]}`} {
		require.True(t, GroupRoutingContentEvent([]byte("data: "+payload+"\n\n")), payload)
	}
}
func TestGroupRoutingStrategies(t *testing.T) {
	o := ResolveGroupRoutingOptions(APIKeyGroupRouting{}, "model", true)
	o.TieBand = 0
	o.HysteresisMargin = 0
	s := GroupRoutingStrategy{Random: func() float64 { return .9 }}
	input := []GroupRoutingCandidate{{GroupID: 1, Rate: .05, TTFT: 5.5, Order: 0}, {GroupID: 2, Rate: .06, TTFT: 4, Order: 1}}
	input[0].Health.State = "closed"
	input[1].Health.State = "closed"
	require.Equal(t, int64(1), s.Order("cost", input, o, 0)[0].GroupID)
	require.Equal(t, int64(2), s.Order("speed", input, o, 0)[0].GroupID)
	require.Equal(t, int64(2), s.Order("balanced", input, o, 0)[0].GroupID)
	o.SpeedWeight = .3
	require.Equal(t, int64(1), s.Order("balanced", input, o, 0)[0].GroupID)
	input[1].TTFT = 3
	require.Equal(t, int64(2), s.Order("balanced", input, o, 0)[0].GroupID)
	input[1].TTFT = 5
	o.SpeedWeight = .5
	require.Equal(t, int64(1), s.Order("balanced", input, o, 0)[0].GroupID)
	o.SpeedWeight = 0
	require.Equal(t, s.Order("cost", input, o, 0), s.Order("balanced", input, o, 0))
	o.SpeedWeight = 1
	require.Equal(t, s.Order("speed", input, o, 0), s.Order("balanced", input, o, 0))
	o.SpeedWeight = .5
	o.HysteresisMargin = .05
	require.Equal(t, int64(2), s.Order("balanced", input, o, 2)[0].GroupID)
	input[0].Rate = 0
	input[0].TTFT = 100
	require.Equal(t, int64(2), s.Order("balanced", input, o, 0)[0].GroupID)
	require.Equal(t, int64(1), s.Order("sequential", input, o, 0)[0].GroupID)
}
func TestGroupRoutingHealthStateMachine(t *testing.T) {
	m := NewMemoryGroupRoutingStore()
	cfg := config.GroupRoutingHealthConfig{}.WithDefaults()
	k := GroupHealthKey{GroupID: 1, Model: "model", Stream: true}
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		require.NoError(t, m.Update(ctx, GroupHealthUpdate{Key: k, Sample: GroupHealthSample{At: time.Now().UnixMilli(), Seconds: 60, Failed: true}}, cfg))
	}
	r, _ := m.Read(ctx, k)
	require.Equal(t, "open", r.State)
	ok, err := m.Probe(ctx, k, 0, time.Second, false)
	require.NoError(t, err)
	require.False(t, ok)
	r.OpenUntil = time.Now().Add(-time.Second).UnixMilli()
	m.Put(k, r)
	ok, err = m.Probe(ctx, k, 0, time.Second, false)
	require.NoError(t, err)
	require.True(t, ok)
	ok, _ = m.Probe(ctx, k, 0, time.Second, false)
	require.False(t, ok)
	for i := 0; i < 2; i++ {
		require.NoError(t, m.Update(ctx, GroupHealthUpdate{Key: k, Sample: GroupHealthSample{At: time.Now().UnixMilli(), Seconds: 1}}, cfg))
		if i == 0 {
			ok, _ = m.Probe(ctx, k, 0, time.Second, false)
			require.True(t, ok)
		}
	}
	r, _ = m.Read(ctx, k)
	require.Equal(t, "closed", r.State)
	require.NoError(t, m.Reset(ctx, k))
	require.NoError(t, m.Update(ctx, GroupHealthUpdate{Key: k, Generation: 0, Sample: GroupHealthSample{Failed: true}}, cfg))
	r, _ = m.Read(ctx, k)
	require.Empty(t, r.Samples)
	require.Equal(t, int64(1), r.Generation)
}
func TestGroupRoutingHealthTimeoutPenalty(t *testing.T) {
	cfg := config.GroupRoutingHealthConfig{}.WithDefaults()
	o := ResolveGroupRoutingOptions(APIKeyGroupRouting{}, "model", true)
	now := time.Now()
	r := GroupHealthRecord{Mean: 2}
	for i := 0; i < 20; i++ {
		r.Samples = append(r.Samples, GroupHealthSample{At: now.UnixMilli(), Seconds: 2})
	}
	fast := summarizeGroupHealth(r, now, cfg, o)
	for i := 0; i < 10; i++ {
		r.Samples[i].Failed = true
		r.Samples[i].Seconds = 60
	}
	slow := summarizeGroupHealth(r, now, cfg, o)
	require.Greater(t, slow.EffectiveTTFT, fast.EffectiveTTFT)
	require.Equal(t, .5, slow.FailureRate)
}
