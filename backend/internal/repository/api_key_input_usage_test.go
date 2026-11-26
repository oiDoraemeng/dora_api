package repository

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestInputUsageKeyPersistenceAndAuthProjection(t *testing.T) {
	repo, client := newAPIKeyRepoSQLite(t)
	ctx := t.Context()
	user := mustCreateAPIKeyRepoUser(t, ctx, client, "usage-policy@test.com")
	key := &service.APIKey{UserID: user.ID, Key: "sk-input-usage-enabled", Name: "enabled", Status: service.StatusActive, InputUsageCorrectionEnabled: true, InputUsageAllowancePercent: 100}
	other := &service.APIKey{UserID: user.ID, Key: "sk-input-usage-other", Name: "other", Status: service.StatusActive, InputUsageAllowancePercent: 100}
	require.NoError(t, repo.Create(ctx, key))
	require.NoError(t, repo.Create(ctx, other))
	loaded, err := repo.GetByKeyForAuth(ctx, key.Key)
	require.NoError(t, err)
	require.True(t, loaded.InputUsageCorrectionEnabled)
	require.Equal(t, 100, loaded.InputUsageAllowancePercent)
	loaded.InputUsageAllowancePercent = 0
	loaded.Name = "must not be overwritten"
	loaded.QuotaUsed = 900
	require.NoError(t, repo.Update(ctx, loaded, service.APIKeyUpdateFields{InputUsageCorrection: true}))
	got, err := repo.GetByID(ctx, key.ID)
	require.NoError(t, err)
	require.Zero(t, got.InputUsageAllowancePercent)
	require.Equal(t, "enabled", got.Name)
	require.Zero(t, got.QuotaUsed)
	// Ordinary key edits cannot disable a policy configured by an administrator.
	got.Name = "renamed"
	got.InputUsageCorrectionEnabled = false
	require.NoError(t, repo.Update(ctx, got, service.APIKeyUpdateFields{Name: true}))
	got, err = repo.GetByKeyForAuth(ctx, key.Key)
	require.NoError(t, err)
	require.True(t, got.InputUsageCorrectionEnabled)
	require.Zero(t, got.InputUsageAllowancePercent)
	unchanged, err := repo.GetByKeyForAuth(ctx, other.Key)
	require.NoError(t, err)
	require.False(t, unchanged.InputUsageCorrectionEnabled)
	require.Equal(t, 100, unchanged.InputUsageAllowancePercent)
}
