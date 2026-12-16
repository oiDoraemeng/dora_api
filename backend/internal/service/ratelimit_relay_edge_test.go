//go:build unit

package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAnthropicRelayHTML403DoesNotDisableAccount(t *testing.T) {
	for _, html := range []string{
		`<!DOCTYPE html><html><head><title>Attention Required! | Cloudflare</title></head><body>Access denied</body></html>`,
		`<html><title>Access Denied</title><body>Request blocked</body></html>`,
	} {
		repo := &relayHTMLEdgeRepo{}
		svc := &RateLimitService{accountRepo: repo}
		account := &Account{ID: 43771, Platform: PlatformAnthropic, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true}
		require.True(t, svc.HandleUpstreamError(context.Background(), account, http.StatusForbidden, nil, []byte(html), "claude-sonnet-5"))
		require.Zero(t, repo.errorCalls, "a CDN HTML page is not an invalid credential")
		require.Equal(t, 1, repo.tempCalls, "brief cooldown must expire without an administrator recovery")
		require.Empty(t, repo.modelRateLimitCalls)
		require.WithinDuration(t, time.Now().Add(30*time.Second), repo.until, time.Second)
		account.TempUnschedulableUntil = &repo.until
		require.False(t, account.IsSchedulable())
		past := time.Now().Add(-time.Second)
		account.TempUnschedulableUntil = &past
		require.True(t, account.IsSchedulable(), "cooldown expiry restores the account without changing status")
	}
}

func TestAnthropicRelayAllEntrypointsReportUpstreamFailureQuality(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, endpoint := range []string{"messages", "chat", "responses", "passthrough"} {
		t.Run(endpoint, func(t *testing.T) {
			svc, account, c, _ := relayEdgeForwardFixture(endpoint, 503, `{"error":{"message":"No available accounts"}}`)
			_, err := forwardRelayEdgeFixture(svc, account, c, endpoint)
			require.Error(t, err)
			success, _ := svc.qualityStats.factors(account, "claude-3-5-sonnet-latest", time.Now())
			require.InDelta(t, .8, success, .001, "all entrypoints must feed failure feedback exactly once")
		})
	}
}

type relayHTMLEdgeRepo struct {
	tempUnschedScopeRepoStub
	until    time.Time
	writeErr error
}

func (r *relayHTMLEdgeRepo) SetTempUnschedulable(ctx context.Context, id int64, until time.Time, reason string) error {
	r.until = until
	_ = r.tempUnschedScopeRepoStub.SetTempUnschedulable(ctx, id, until, reason)
	return r.writeErr
}

func TestAnthropicRelayHTML403HonorsPoolModeAndExplicitRules(t *testing.T) {
	for _, tc := range []struct {
		name        string
		credentials map[string]any
	}{
		{"pool mode", map[string]any{"pool_mode": true}},
		{"unhandled code", map[string]any{"custom_error_codes_enabled": true, "custom_error_codes": []any{float64(429)}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &tempUnschedScopeRepoStub{}
			svc := &RateLimitService{accountRepo: repo}
			account := &Account{ID: 1, Platform: PlatformAnthropic, Type: AccountTypeAPIKey, Credentials: tc.credentials}
			require.False(t, svc.HandleUpstreamError(context.Background(), account, 403, nil, []byte(`<html>Access Denied</html>`), "m"))
			require.Zero(t, repo.tempCalls)
			require.Zero(t, repo.errorCalls)
		})
	}
	repo := &tempUnschedScopeRepoStub{}
	svc := &RateLimitService{accountRepo: repo}
	account := newTempUnschedScopeAccount(TempUnschedScopeModel, map[string]any{"error_code": float64(403), "keywords": []any{"Access Denied"}})
	account.Platform = PlatformAnthropic
	require.True(t, svc.HandleUpstreamError(context.Background(), account, 403, nil, []byte(`<html>Access Denied</html>`), "m"))
	require.Len(t, repo.modelRateLimitCalls, 1, "explicit model rule keeps its original scope")
	require.Zero(t, repo.tempCalls)
	require.Zero(t, repo.errorCalls)
}

func TestAnthropicRelayHTML403PersistenceFailureDoesNotDisable(t *testing.T) {
	repo := &relayHTMLEdgeRepo{writeErr: errors.New("database unavailable")}
	svc := &RateLimitService{accountRepo: repo}
	account := &Account{ID: 1, Platform: PlatformAnthropic, Type: AccountTypeAPIKey}
	require.True(t, svc.HandleUpstreamError(context.Background(), account, 403, nil, []byte(`<html>Access Denied</html>`), "m"))
	require.Zero(t, repo.errorCalls)
}

func TestAnthropicRelayPassthroughDoesNotReplayAfterOutput(t *testing.T) {
	gin.SetMode(gin.TestMode)
	prefix := "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":5}}}\n\n"
	payload := prefix + "event: error\ndata: {\"type\":\"error\",\"error\":{\"type\":\"api_error\",\"message\":\"No available accounts\"}}\n\n"
	svc, account, c, repo := relayEdgeForwardFixture("passthrough", 200, payload)
	_, err := forwardRelayEdgeFixture(svc, account, c, "passthrough")
	require.Error(t, err)
	var failover *UpstreamFailoverError
	require.False(t, errors.As(err, &failover))
	require.True(t, c.Writer.Written())
	require.Empty(t, repo.modelRateLimitCalls)
}

func TestAnthropicRelayPassthroughKeepsOtherStreamErrorsUnchanged(t *testing.T) {
	gin.SetMode(gin.TestMode)
	payload := "event: error\ndata: {\"type\":\"error\",\"error\":{\"type\":\"invalid_request_error\",\"message\":\"invalid input\"}}\n\n"
	svc, account, c, repo := relayEdgeForwardFixture("passthrough", 200, payload)
	_, err := forwardRelayEdgeFixture(svc, account, c, "passthrough")
	require.Error(t, err)
	var failover *UpstreamFailoverError
	require.False(t, errors.As(err, &failover))
	require.True(t, c.Writer.Written())
	require.Empty(t, repo.modelRateLimitCalls)
	require.Zero(t, repo.errorCalls)
}

func TestAnthropicRelayPoolCooldownFollowsActualMappedModel(t *testing.T) {
	repo := &tempUnschedScopeRepoStub{}
	svc := &RateLimitService{accountRepo: repo}
	account := &Account{ID: 1, Platform: PlatformAnthropic, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true,
		Credentials: map[string]any{"model_mapping": map[string]any{"alias-a": "haiku-target", "alias-b": "haiku-target", "other": "other-target"}}}
	require.True(t, svc.HandleUpstreamError(context.Background(), account, 503, nil, []byte(`{"error":{"message":"No available accounts"}}`), "alias-a"))
	require.Len(t, repo.modelRateLimitCalls, 1)
	call := repo.modelRateLimitCalls[0]
	require.Equal(t, "haiku-target", call.scope)
	setAccountModelRateLimitSnapshot(account, call.scope, call.resetAt, call.reason, time.Now())
	require.False(t, account.IsSchedulableForModel("alias-a"))
	require.False(t, account.IsSchedulableForModel("alias-b"))
	require.True(t, account.IsSchedulableForModel("other"))
}

func TestAnthropicRelayEmptyPoolSSEBeforeOutputCanFailover(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, endpoint := range []string{"messages", "chat", "responses", "passthrough"} {
		t.Run(endpoint, func(t *testing.T) {
			svc, account, c, repo := relayEdgeForwardFixture(endpoint, 200, "event: error\ndata: {\"type\":\"error\",\"error\":{\"type\":\"api_error\",\"message\":\"No available accounts\"}}\n\n")
			_, err := forwardRelayEdgeFixture(svc, account, c, endpoint)
			var failure *UpstreamFailoverError
			require.ErrorAs(t, err, &failure)
			require.Equal(t, 503, failure.StatusCode)
			require.False(t, c.Writer.Written(), "an early error must not commit a 200 response")
			require.Len(t, repo.modelRateLimitCalls, 1)
		})
	}
}

func relayEdgeForwardFixture(endpoint string, status int, payload string) (*GatewayService, *Account, *gin.Context, *tempUnschedScopeRepoStub) {
	repo := &tempUnschedScopeRepoStub{}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/messages", nil)
	contentType := "application/json"
	if status == 200 {
		contentType = "text/event-stream"
	}
	upstream := &anthropicHTTPUpstreamRecorder{resp: &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {contentType}}, Body: io.NopCloser(strings.NewReader(payload))}}
	cfg := &config.Config{Gateway: config.GatewayConfig{MaxLineSize: defaultMaxLineSize}}
	svc := &GatewayService{cfg: cfg, accountRepo: repo, httpUpstream: upstream, rateLimitService: &RateLimitService{accountRepo: repo}, deferredService: &DeferredService{}, responseHeaderFilter: compileResponseHeaderFilter(cfg)}
	account := newAnthropicAPIKeyAccountForTest()
	account.Extra["anthropic_passthrough"] = endpoint == "passthrough"
	return svc, account, c, repo
}

func forwardRelayEdgeFixture(svc *GatewayService, account *Account, c *gin.Context, endpoint string) (*ForwardResult, error) {
	body := []byte(`{"model":"claude-3-5-sonnet-latest","stream":true,"max_tokens":32,"messages":[{"role":"user","content":"hello"}]}`)
	switch endpoint {
	case "responses":
		return svc.ForwardAsResponses(context.Background(), c, account, []byte(`{"model":"claude-3-5-sonnet-latest","stream":true,"input":"hello"}`), nil)
	case "chat":
		return svc.ForwardAsChatCompletions(context.Background(), c, account, body, nil)
	default:
		parsed, err := ParseGatewayRequest(NewRequestBodyRef(body), PlatformAnthropic)
		if err != nil {
			return nil, err
		}
		return svc.Forward(context.Background(), c, account, parsed)
	}
}

func TestAnthropicRelayStructured403KeepsCredentialHandling(t *testing.T) {
	repo := &tempUnschedScopeRepoStub{}
	svc := &RateLimitService{accountRepo: repo}
	account := &Account{ID: 1, Platform: PlatformAnthropic, Type: AccountTypeAPIKey}
	require.True(t, svc.HandleUpstreamError(context.Background(), account, 403, nil, []byte(`{"error":{"type":"permission_error","message":"account disabled"}}`), "claude-sonnet-5"))
	require.Equal(t, 1, repo.errorCalls)
	require.Zero(t, repo.tempCalls)
}

func TestAnthropicRelaySSEEmptyPoolUses503OnlyBeforeOutput(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, outputStarted := range []bool{false, true} {
		repo := &tempUnschedScopeRepoStub{}
		svc := &GatewayService{accountRepo: repo, rateLimitService: &RateLimitService{accountRepo: repo}}
		account := &Account{ID: 43960, Platform: PlatformAnthropic, Type: AccountTypeAPIKey}
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("POST", "/v1/messages", nil)
		const raw = `{"type":"error","error":{"type":"api_error","message":"No available accounts: no available accounts"}}`
		err := svc.sseStreamErrorEventFailover(context.Background(), c, account, &http.Response{StatusCode: 200, Header: http.Header{}}, raw, "claude-haiku-5-5", outputStarted)
		if outputStarted {
			require.Equal(t, 403, err.StatusCode)
			require.Empty(t, repo.modelRateLimitCalls)
		} else {
			require.Equal(t, 503, err.StatusCode)
			require.Len(t, repo.modelRateLimitCalls, 1)
		}
		require.Zero(t, repo.errorCalls)
	}
}
