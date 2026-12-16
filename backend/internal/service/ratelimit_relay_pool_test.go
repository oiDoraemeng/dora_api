//go:build unit

package service

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAnthropicRelayEmptyPoolCoolsOnlyRequestedModel(t *testing.T) {
	repo := &tempUnschedScopeRepoStub{}
	svc := &RateLimitService{accountRepo: repo}
	account := &Account{ID: 43960, Platform: PlatformAnthropic, Type: AccountTypeAPIKey, Credentials: map[string]any{}}
	before := time.Now()
	handled := svc.HandleUpstreamError(context.Background(), account, http.StatusServiceUnavailable, nil,
		[]byte(`{"type":"error","error":{"type":"api_error","message":"No available accounts: no available accounts"}}`), "claude-sonnet-5")
	require.True(t, handled)
	require.Len(t, repo.modelRateLimitCalls, 1)
	call := repo.modelRateLimitCalls[0]
	require.Equal(t, account.ID, call.accountID)
	require.Equal(t, "claude-sonnet-5", call.scope)
	require.Equal(t, relayPoolUnavailableReason, call.reason)
	require.WithinDuration(t, before.Add(15*time.Second), call.resetAt, time.Second)
	require.Zero(t, repo.tempCalls)
	require.Zero(t, repo.errorCalls)
}

func TestAnthropicRelayPoolCooldownIgnoresOtherFailuresAndPoolMode(t *testing.T) {
	for _, tc := range []struct {
		name, platform, typ, body, model string
		status                           int
		credentials                      map[string]any
	}{
		{name: "generic 503", platform: PlatformAnthropic, typ: AccountTypeAPIKey, status: 503, body: `{"error":{"message":"upstream unavailable"}}`, model: "claude-sonnet-5"},
		{name: "request text is not error", platform: PlatformAnthropic, typ: AccountTypeAPIKey, status: 503, body: `{"request":{"message":"No available accounts"}}`, model: "claude-sonnet-5"},
		{name: "wrong status", platform: PlatformAnthropic, typ: AccountTypeAPIKey, status: 400, body: `{"error":{"message":"No available accounts"}}`, model: "claude-sonnet-5"},
		{name: "pool mode", platform: PlatformAnthropic, typ: AccountTypeAPIKey, status: 503, body: `{"error":{"message":"No available accounts"}}`, model: "claude-sonnet-5", credentials: map[string]any{"pool_mode": true}},
		{name: "other platform", platform: PlatformOpenAI, typ: AccountTypeAPIKey, status: 503, body: `{"error":{"message":"No available accounts"}}`, model: "gpt-6"},
		{name: "oauth", platform: PlatformAnthropic, typ: AccountTypeOAuth, status: 503, body: `{"error":{"message":"No available accounts"}}`, model: "claude-sonnet-5"},
		{name: "unknown model", platform: PlatformAnthropic, typ: AccountTypeAPIKey, status: 503, body: `{"error":{"message":"No available accounts"}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &tempUnschedScopeRepoStub{}
			svc := &RateLimitService{accountRepo: repo}
			account := &Account{ID: 1, Platform: tc.platform, Type: tc.typ, Credentials: tc.credentials}
			require.False(t, svc.handleAnthropicRelayPoolUnavailable(context.Background(), account, tc.status, []byte(tc.body), tc.model))
			require.Empty(t, repo.modelRateLimitCalls)
			require.Zero(t, repo.tempCalls)
		})
	}
}
