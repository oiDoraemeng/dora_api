package service

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type routingRateRepo struct {
	UserGroupRateRepository
	rate *float64
	err  error
}

func (r routingRateRepo) GetByUserAndGroup(context.Context, int64, int64) (*float64, error) {
	return r.rate, r.err
}

func TestGroupRoutingEffectiveRateGuard(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	cap := .2
	override := .15
	key := &APIKey{UserID: 1, MaxRateMultiplier: &cap}
	group := &Group{ID: 2, RateMultiplier: 1}
	svc := &APIKeyService{userGroupRateRepo: routingRateRepo{rate: &override}}
	got, err := svc.ResolveRoutingRate(ctx, key, group, now)
	require.NoError(t, err)
	require.Equal(t, override, got)
	cap = .1
	_, err = svc.ResolveRoutingRate(ctx, key, group, now)
	require.Error(t, err)
	cap = 0
	override = 0
	got, err = svc.ResolveRoutingRate(ctx, key, group, now)
	require.NoError(t, err)
	require.Zero(t, got)
	override = .001
	_, err = svc.ResolveRoutingRate(ctx, key, group, now)
	require.Error(t, err)
	key.MaxRateMultiplier = nil
	svc.userGroupRateRepo = routingRateRepo{err: errors.New("unavailable")}
	_, err = svc.ResolveRoutingRate(ctx, key, group, now)
	require.Error(t, err, "unknown effective prices must fail closed")
	svc.userGroupRateRepo = nil
	group.RateMultiplier = math.Inf(1)
	_, err = svc.ResolveRoutingRate(ctx, key, group, now)
	require.Error(t, err)
}

func TestGroupRoutingRateRecheckDisablesAdminFallback(t *testing.T) {
	cap := .5
	groupID := int64(1)
	fallback := int64(999)
	group := &Group{ID: 1, RateMultiplier: .1, FallbackGroupID: &fallback, FallbackGroupIDOnInvalidRequest: &fallback}
	key := &APIKey{GroupID: &groupID, Group: group, MaxRateMultiplier: &cap}
	svc := &APIKeyService{}
	a := &GroupRoutingAttempt{Request: &GroupRoutingRequest{PricingAt: time.Now()}, GroupID: 1, Rate: .1}
	ctx := WithGroupRoutingAttempt(context.Background(), a)
	prepared, err := svc.PrepareRoutingAttempt(ctx, key)
	require.NoError(t, err)
	require.Nil(t, prepared.Group.FallbackGroupID)
	require.Nil(t, prepared.Group.FallbackGroupIDOnInvalidRequest)
	require.NotNil(t, key.Group.FallbackGroupID)
	group.RateMultiplier = 1
	_, err = svc.PrepareRoutingAttempt(ctx, key)
	require.Error(t, err)
	_, err = svc.PrepareRoutingAttempt(context.Background(), key)
	require.Error(t, err, "explicit group and single-group keys must also honor the cap")
}

func TestGroupRoutingCostUsesRateThenLatencyThenOrder(t *testing.T) {
	o := ResolveGroupRoutingOptions(APIKeyGroupRouting{}, "m", true)
	in := []GroupRoutingCandidate{{GroupID: 1, Rate: .1, TTFT: 1, Order: 0}, {GroupID: 2, Rate: .05, TTFT: 55, Order: 1}, {GroupID: 3, Rate: .1, TTFT: 1, Order: 2}, {GroupID: 4, Rate: .1, TTFT: 2, Order: 3}}
	out := (GroupRoutingStrategy{}).Order("cost", in, o, 0)
	require.Equal(t, []int64{2, 1, 3, 4}, []int64{out[0].GroupID, out[1].GroupID, out[2].GroupID, out[3].GroupID})
}
