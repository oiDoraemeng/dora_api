package service

import (
	"context"
	"log/slog"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

func validateInputUsageAllowance(value *int) error {
	if value != nil && (*value < 0 || *value > 10000) {
		return infraerrors.BadRequest("INPUT_USAGE_ALLOWANCE_INVALID", "input usage allowance must be between 0 and 10000 percent")
	}
	return nil
}

func (s *adminServiceImpl) AdminUpdateAPIKeyInputUsage(ctx context.Context, keyID int64, enabled *bool, allowance *int) (*APIKey, error) {
	if err := validateInputUsageAllowance(allowance); err != nil {
		return nil, err
	}
	key, err := s.apiKeyRepo.GetByID(ctx, keyID)
	if err != nil {
		return nil, err
	}
	if enabled == nil && allowance == nil {
		return key, nil
	}
	if enabled != nil {
		key.InputUsageCorrectionEnabled = *enabled
	}
	if allowance != nil {
		key.InputUsageAllowancePercent = *allowance
	}
	if err := s.apiKeyRepo.Update(ctx, key, APIKeyUpdateFields{InputUsageCorrection: true}); err != nil {
		return nil, err
	}
	if s.authCacheInvalidator != nil {
		s.authCacheInvalidator.InvalidateAuthCacheByKey(ctx, key.Key)
	}
	slog.Info("admin.api_key_input_usage_updated", "api_key_id", key.ID, "enabled", key.InputUsageCorrectionEnabled, "allowance_percent", key.InputUsageAllowancePercent)
	return key, nil
}
