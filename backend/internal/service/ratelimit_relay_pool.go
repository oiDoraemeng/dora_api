package service

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

const relayPoolUnavailableCooldown = 15 * time.Second
const relayPoolUnavailableReason = "upstream_503_pool_unavailable"

// A relay with no usable account cannot serve this model immediately. Cool
// only that account/model briefly; do not disable the account or unrelated
// models, and retain pool-mode and explicit error-rule behavior.
func (s *RateLimitService) handleAnthropicRelayPoolUnavailable(ctx context.Context, account *Account, status int, body []byte, model string) bool {
	if s == nil || s.accountRepo == nil || !isAnthropicRelayPoolUnavailable(account, status, body) ||
		account.IsPoolMode() || !account.ShouldHandleErrorCode(status) {
		return false
	}
	modelKey := modelRateLimitKeyForUpstreamModelNotFound(ctx, account, model)
	if modelKey == "" {
		return false
	}
	until := time.Now().Add(relayPoolUnavailableCooldown)
	if err := s.accountRepo.SetModelRateLimit(ctx, account.ID, modelKey, until, relayPoolUnavailableReason); err != nil {
		slog.Warn("relay_pool_cooldown_failed", "account_id", account.ID, "model", modelKey, "error", err)
		return true // Still fail over this request if persistence is unavailable.
	}
	slog.Info("relay_pool_model_cooldown", "account_id", account.ID, "model", modelKey, "until", until)
	return true
}

func isAnthropicRelayPoolUnavailable(account *Account, status int, body []byte) bool {
	if account == nil || account.Platform != PlatformAnthropic || account.Type != AccountTypeAPIKey || status != http.StatusServiceUnavailable {
		return false
	}
	message := strings.ToLower(strings.TrimSpace(extractUpstreamErrorMessage(body)))
	return message == "no available accounts" || strings.HasPrefix(message, "no available accounts:")
}
