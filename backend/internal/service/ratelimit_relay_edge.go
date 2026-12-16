package service

import (
	"context"
	"log/slog"
	"time"
)

const anthropicRelayHTMLCooldown = 30 * time.Second
const anthropicRelayHTMLCooldownReason = "upstream_403_html"

// HTML access-denied pages describe an edge/endpoint problem, not invalid
// API credentials. Give another account a chance and allow automatic recovery.
// Explicit admin rules and pool-mode behavior run before this default handler.
func (s *RateLimitService) handleAnthropicRelayHTMLForbidden(ctx context.Context, account *Account) bool {
	until := time.Now().Add(anthropicRelayHTMLCooldown)
	s.notifyAccountSchedulingBlocked(account, until, anthropicRelayHTMLCooldownReason)
	if s.accountRepo != nil {
		if err := s.accountRepo.SetTempUnschedulable(ctx, account.ID, until, anthropicRelayHTMLCooldownReason); err != nil {
			slog.Warn("anthropic_relay_html_cooldown_failed", "account_id", account.ID, "error", err)
		}
	}
	slog.Warn("anthropic_relay_html_cooldown", "account_id", account.ID, "until", until)
	return true
}
