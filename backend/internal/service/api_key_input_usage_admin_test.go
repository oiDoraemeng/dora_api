//go:build unit

package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAdminInputUsagePolicyInvalidatesAuthCache(t *testing.T) {
	repo := &apiKeyRepoStubForGroupUpdate{key: &APIKey{ID: 1, Key: "sk-input-policy", InputUsageAllowancePercent: 100}}
	cache := &authCacheInvalidatorStub{}
	svc := &adminServiceImpl{apiKeyRepo: repo, authCacheInvalidator: cache}
	enabled, allowance := true, 40
	key, err := svc.AdminUpdateAPIKeyInputUsage(t.Context(), 1, &enabled, &allowance)
	require.NoError(t, err)
	require.True(t, key.InputUsageCorrectionEnabled)
	require.Equal(t, 40, key.InputUsageAllowancePercent)
	require.Equal(t, []string{"sk-input-policy"}, cache.keys)
	allowance = -1
	_, err = svc.AdminUpdateAPIKeyInputUsage(t.Context(), 1, &enabled, &allowance)
	require.Error(t, err)
	require.Len(t, cache.keys, 1)
}
