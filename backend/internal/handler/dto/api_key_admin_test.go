package dto

import (
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestInputUsagePolicyVisibleOnlyInAdminDTO(t *testing.T) {
	key := &service.APIKey{ID: 1, InputUsageCorrectionEnabled: true, InputUsageAllowancePercent: 100}
	user, err := json.Marshal(APIKeyFromService(key))
	require.NoError(t, err)
	require.NotContains(t, string(user), "input_usage_")
	admin, err := json.Marshal(APIKeyFromServiceAdmin(key))
	require.NoError(t, err)
	require.Contains(t, string(admin), `"input_usage_correction_enabled":true`)
	require.Contains(t, string(admin), `"input_usage_allowance_percent":100`)
	key.InputUsageCorrectionEnabled = false
	key.InputUsageAllowancePercent = 0
	admin, err = json.Marshal(APIKeyFromServiceAdmin(key))
	require.NoError(t, err)
	require.Contains(t, string(admin), `"input_usage_correction_enabled":false`)
	require.Contains(t, string(admin), `"input_usage_allowance_percent":0`)
}
