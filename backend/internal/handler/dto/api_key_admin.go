package dto

import "github.com/Wei-Shaw/sub2api/internal/service"

// Admin-only policy fields are deliberately absent from ordinary user DTOs.
func APIKeyFromServiceAdmin(key *service.APIKey) *APIKey {
	result := APIKeyFromService(key)
	if result != nil {
		enabled, allowance := key.InputUsageCorrectionEnabled, key.InputUsageAllowancePercent
		result.InputUsageCorrectionEnabled = &enabled
		result.InputUsageAllowancePercent = &allowance
	}
	return result
}
