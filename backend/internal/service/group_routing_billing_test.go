package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGroupRoutingDiscardedAttemptNeverChargesUser(t *testing.T) {
	a := &GroupRoutingAttempt{GroupID: 7, Discarded: true}
	usage := &UsageLog{RequestID: "client-request", ActualCost: 5, TotalCost: 3}
	applied, err := applyUsageBilling(WithGroupRoutingAttempt(context.Background(), a), usage.RequestID, usage, nil, nil, nil)
	require.NoError(t, err)
	require.False(t, applied)
	require.Zero(t, usage.ActualCost)
	require.Equal(t, 3., usage.TotalCost, "retain measured upstream cost")
	require.NotEqual(t, "client-request", usage.RequestID, "failed attempt must not consume the success deduplication ID")
	require.LessOrEqual(t, len(usage.RequestID), 64)
}

func TestGroupRoutingConversationAnchorSurvivesNewMessages(t *testing.T) {
	initial := []byte(`{"messages":[{"role":"user","content":"question"}]}`)
	later := []byte(`{"messages":[{"role":"user","content":"question"},{"role":"assistant","content":"answer"},{"role":"user","content":"continue"}]}`)
	require.Equal(t, GroupRoutingContentSessionSeed(initial, "messages", 1), GroupRoutingContentSessionSeed(later, "messages", 1))
	require.NotEqual(t, GroupRoutingContentSessionSeed(initial, "messages", 1), GroupRoutingContentSessionSeed(initial, "messages", 2))
}
