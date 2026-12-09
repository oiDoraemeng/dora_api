package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInputUsagePolicyAuthCacheRoundtrip(t *testing.T) {
	for _, allowance := range []int{0, 100, 200} {
		svc := &APIKeyService{}
		key := &APIKey{ID: 1, UserID: 2, Key: "sk-policy", Status: StatusActive, User: &User{ID: 2, Status: StatusActive}, InputUsageCorrectionEnabled: true, InputUsageAllowancePercent: allowance}
		payload, err := json.Marshal(&APIKeyAuthCacheEntry{Snapshot: svc.snapshotFromAPIKey(context.Background(), key)})
		require.NoError(t, err)
		var cached APIKeyAuthCacheEntry
		require.NoError(t, json.Unmarshal(payload, &cached))
		got, used, err := svc.applyAuthCacheEntry(key.Key, &cached)
		require.NoError(t, err)
		require.True(t, used)
		require.True(t, got.InputUsageCorrectionEnabled)
		require.Equal(t, allowance, got.InputUsageAllowancePercent)
	}
	svc := &APIKeyService{}
	_, used, err := svc.applyAuthCacheEntry("old", &APIKeyAuthCacheEntry{Snapshot: &APIKeyAuthSnapshot{Version: 25}})
	require.NoError(t, err)
	require.False(t, used)
}

func TestInputUsageAllowanceValidation(t *testing.T) {
	for _, allowance := range []int{0, 40, 100, 10000} {
		require.NoError(t, validateInputUsageAllowance(&allowance))
	}
	for _, allowance := range []int{-1, 10001} {
		require.Error(t, validateInputUsageAllowance(&allowance))
	}
}
