package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/pkg/requestmodel"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

var errGroupTTFT = errors.New("ttft_timeout")
var errGroupDeadline = errors.New("routing_deadline")
var errGroupTotal = errors.New("total_timeout")

type GroupRoutingExecutor struct {
	keys    *service.APIKeyService
	gateway *service.GatewayService
	health  *service.GroupRoutingHealthTracker
}

func NewGroupRoutingExecutor(h *Handlers, keys *service.APIKeyService) *GroupRoutingExecutor {
	var health *service.GroupRoutingHealthTracker
	var gateway *service.GatewayService
	if keys != nil {
		health = keys.RoutingHealth
	}
	if h != nil && h.Gateway != nil {
		gateway = h.Gateway.gatewayService
	}
	if health == nil {
		health = service.NewGroupRoutingHealthTracker(nil, config.GroupRoutingHealthConfig{})
	}
	return &GroupRoutingExecutor{keys: keys, gateway: gateway, health: health}
}

// Wrap uses a dedicated, cached protocol adapter chain. It never re-enters the
// server router and never runs global authentication, request logging or limits twice.
func (e *GroupRoutingExecutor) Wrap(terminal gin.HandlerFunc, policies ...gin.HandlerFunc) gin.HandlerFunc {
	var mu sync.Mutex
	engines := map[string]*gin.Engine{}
	return func(c *gin.Context) {
		r := service.GroupRoutingRequestFromContext(c.Request.Context())
		if r == nil {
			terminal(c)
			return
		}
		path := c.FullPath()
		if path == "" {
			path = c.Request.URL.Path
		}
		mu.Lock()
		adapter := engines[path]
		if adapter == nil {
			adapter = gin.New()
			chain := []gin.HandlerFunc{func(ac *gin.Context) {
				attempt := service.GroupRoutingAttemptFromContext(ac.Request.Context())
				if attempt.Request.ForcePlatform != "" {
					ac.Set(string(middleware.ContextKeyForcePlatform), attempt.Request.ForcePlatform)
				}
				ac.Next()
				attempt.ContextValues = ac.Keys
			}}
			chain = append(chain, policies...)
			chain = append(chain, terminal)
			adapter.Handle(http.MethodPost, path, chain...)
			engines[path] = adapter
		}
		mu.Unlock()
		e.execute(c, r, adapter)
	}
}

func (e *GroupRoutingExecutor) candidates(ctx context.Context, r *service.GroupRoutingRequest) ([]service.GroupRoutingCandidate, error) {
	groups, err := e.keys.AvailableAPIKeyGroups(ctx, r.Key)
	if err != nil {
		return nil, err
	}
	out := []service.GroupRoutingCandidate{}
	for i, g := range groups {
		if r.ForcePlatform != "" && g.Platform != r.ForcePlatform && g.Platform != service.PlatformComposite {
			continue
		}
		if !g.ModelAllowlist.Allows(r.Model) {
			continue
		}
		if r.Endpoint == "gemini" && g.Platform != service.PlatformGemini && g.Platform != service.PlatformAntigravity && g.Platform != service.PlatformComposite {
			continue
		}
		// A known native provider is a compatibility constraint unless the group has
		// an explicit allowlist for aliases or a composite route.
		if platform, known := service.DetectModelPlatform(r.Model); known && g.Platform != platform && g.Platform != service.PlatformComposite && g.Platform != service.PlatformAntigravity && !g.ModelAllowlistEnabled() {
			continue
		}
		rate, rateErr := e.keys.ResolveRoutingRate(ctx, r.Key, g, r.PricingAt)
		if rateErr != nil {
			continue
		}
		if e.gateway != nil {
			diagnostic := e.gateway.DiagnoseModelAvailabilityForPlatform(ctx, &g.ID, r.Model, g.Platform)
			if diagnostic.HasAccountsInPool && !diagnostic.HasModelSupport {
				continue
			}
		}
		k := service.GroupHealthKey{GroupID: g.ID, Model: r.Model, Endpoint: r.Endpoint, Stream: r.Stream}
		snapshot := e.health.Snapshot(ctx, k, r.Options)
		out = append(out, service.GroupRoutingCandidate{GroupID: g.ID, Rate: rate, TTFT: snapshot.EffectiveTTFT, Order: i, Health: snapshot})
	}
	return out, nil
}

func (e *GroupRoutingExecutor) execute(c *gin.Context, r *service.GroupRoutingRequest, adapter http.Handler) {
	ctx := c.Request.Context()
	start := time.Now()
	if r.PricingAt.IsZero() {
		r.PricingAt = start
	}
	deadline := start.Add(r.Options.Deadline)
	candidates, err := e.candidates(ctx, r)
	if err != nil {
		c.AbortWithStatusJSON(503, gin.H{"error": gin.H{"type": "routing_unavailable", "message": "Unable to load group candidates"}})
		return
	}
	preferredKey := fmt.Sprintf("preferred:%d:%s:%s:%t", r.Key.ID, r.Model, r.Endpoint, r.Stream)
	preferred := e.health.Affinity(ctx, preferredKey)
	ordered := (service.GroupRoutingStrategy{}).Order(r.Key.GroupRouting.Mode, candidates, r.Options, preferred)
	stable := (service.GroupRoutingStrategy{DisableSampling: true}).Order(r.Key.GroupRouting.Mode, candidates, r.Options, preferred)
	if len(stable) > 0 {
		e.health.Bind(ctx, preferredKey, stable[0].GroupID)
	}
	stickyKey := fmt.Sprintf("session:%d:%s:%s", r.Key.ID, r.Session, r.Endpoint)
	if r.Session != "" {
		sticky := e.health.Affinity(ctx, stickyKey)
		for i, v := range ordered {
			if v.GroupID == sticky && v.Health.State == "closed" && v.Health.RetryAfter <= time.Now().UnixMilli() {
				selected := ordered[i]
				copy(ordered[1:i+1], ordered[:i])
				ordered[0] = selected
				break
			}
		}
	}
	trace := &service.GroupRoutingTrace{Mode: r.Key.GroupRouting.Mode, Model: r.Model, Endpoint: r.Endpoint, Candidates: ordered}
	available := []service.GroupRoutingCandidate{}
	var forcedProbe int64
	for _, candidate := range ordered {
		trace.Degraded = trace.Degraded || candidate.Health.Degraded
		if candidate.Health.State == "closed" && candidate.Health.RetryAfter <= time.Now().UnixMilli() {
			available = append(available, candidate)
		} else if candidate.Health.State == "half-open" {
			available = append(available, candidate)
		} else {
			trace.Attempts = append(trace.Attempts, service.GroupRoutingAttemptTrace{GroupID: candidate.GroupID, Reason: "circuit_open", Rate: candidate.Rate})
		}
	}
	if len(available) == 0 && len(ordered) > 0 {
		// Force at most one recovery lease, still respecting Retry-After.
		best := append([]service.GroupRoutingCandidate(nil), ordered...)
		sortRecoveryCandidates(best)
		for _, candidate := range best {
			if e.health.Probe(ctx, candidate.Health.GroupHealthKey, candidate.Health.Generation, r.Options.TotalTimeout, true) {
				available = append(available, candidate)
				forcedProbe = candidate.GroupID
				break
			}
		}
	}
	if len(available) > r.Options.MaxSwitches+1 {
		available = available[:r.Options.MaxSwitches+1]
	}
	var discarded []*service.GroupRoutingAttempt
	defer func() {
		for _, attempt := range discarded {
			attempt.RunUsageTasks()
		}
	}()
	for i, candidate := range available {
		if candidate.Health.State != "closed" && forcedProbe != candidate.GroupID && !e.health.Probe(ctx, candidate.Health.GroupHealthKey, candidate.Health.Generation, r.Options.TotalTimeout, false) {
			continue
		}
		if ctx.Err() != nil {
			return
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			break
		}
		a := &service.GroupRoutingAttempt{Request: r, GroupID: candidate.GroupID, Rate: candidate.Rate, Trace: trace}
		attemptCtx, cancel := context.WithCancelCause(context.WithoutCancel(ctx))
		a.Cancel = cancel
		attemptCtx = service.WithGroupRoutingAttempt(attemptCtx, a)
		attemptCtx = httputil.WithUpstreamLifecycle(attemptCtx, attemptCtx, a.Start)
		attemptCtx = service.WithGroupRoutingRequest(attemptCtx, r)
		budgetTimer := time.AfterFunc(remaining, func() { a.ExpireBeforeContent(errGroupDeadline) })
		var firstTimer, totalTimer *time.Timer
		var timerMu sync.Mutex
		a.StartHook = func() {
			timerMu.Lock()
			defer timerMu.Unlock()
			totalTimer = time.AfterFunc(r.Options.TotalTimeout, func() { a.CancelAttempt(errGroupTotal) })
			if r.Stream && i < len(available)-1 {
				firstTimer = time.AfterFunc(r.Options.FirstTokenTimeout, func() { a.ExpireBeforeContent(errGroupTTFT) })
			}
		}
		writer := newGroupRoutingWriter(c.Writer, a)
		writer.onContent = func() {
			budgetTimer.Stop()
			timerMu.Lock()
			if firstTimer != nil {
				firstTimer.Stop()
			}
			timerMu.Unlock()
		}
		stopClient := context.AfterFunc(ctx, func() {
			a.ExpireBeforeContent(ctx.Err())
		})
		stopKeepalive := make(chan struct{})
		keepaliveDone := make(chan struct{})
		go func() {
			defer close(keepaliveDone)
			if !r.Stream || !r.Options.Keepalive {
				return
			}
			ticker := time.NewTicker(10 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					writer.Keepalive()
				case <-stopKeepalive:
					return
				case <-attemptCtx.Done():
					return
				}
			}
		}()
		request := c.Request.Clone(attemptCtx)
		request.Header = request.Header.Clone()
		request.Header.Set(middleware.APIKeyGroupHeader, strconv.FormatInt(candidate.GroupID, 10))
		requestmodel.ResetRequestBody(request, r.Body)
		attemptStart := time.Now()
		adapter.ServeHTTP(writer, request)
		defer a.ReleaseReservations()
		close(stopKeepalive)
		<-keepaliveDone
		stopClient()
		budgetTimer.Stop()
		timerMu.Lock()
		if firstTimer != nil {
			firstTimer.Stop()
		}
		if totalTimer != nil {
			totalTimer.Stop()
		}
		timerMu.Unlock()
		cause := context.Cause(attemptCtx)
		status := writer.Status()
		responseBody := writer.Body()
		if failure := writer.FailureBody(); len(failure) > 0 {
			responseBody = failure
			if status < 400 {
				status = 502
			}
		}
		if ((!r.Stream && len(responseBody) == 0) || (r.Stream && !a.ContentStarted())) && status < 400 && cause == nil {
			status = 502
		}
		reason, retry, healthFailure := classifyGroupRoutingResult(status, responseBody, cause)
		content := a.ContentStarted()
		if content {
			retry = false
		}
		if ctx.Err() != nil && !content {
			cancel(ctx.Err())
			return
		}
		ttft := a.ContentLatency()
		duration := time.Since(attemptStart)
		if reason == "ttft_timeout" {
			ttft = r.Options.FirstTokenTimeout
		}
		trace.Attempts = append(trace.Attempts, service.GroupRoutingAttemptTrace{GroupID: candidate.GroupID, DurationMS: duration.Milliseconds(), TTFTMS: ttft.Milliseconds(), Reason: reason, Status: status, Rate: candidate.Rate})
		if ctx.Err() == nil && (healthFailure || reason == "success") {
			sample := ttft.Seconds()
			if sample <= 0 {
				sample = duration.Seconds()
			}
			e.health.Record(ctx, candidate.Health.GroupHealthKey, candidate.Health.Generation, sample, healthFailure, parseRoutingRetryAfter(writer.Header().Get("Retry-After")))
		}
		if !retry {
			for key, value := range a.ContextValues {
				c.Set(key, value)
			}
			if reason == "success" || content {
				trace.SelectedGroupID = candidate.GroupID
				if r.Session != "" {
					e.health.Bind(ctx, stickyKey, candidate.GroupID)
				}
				a.RunUsageTasks()
			}
			cancel(nil)
			if !content {
				if r.Stream && c.Writer.Written() && (status >= 400 || reason == "content_refused") {
					payload := gin.H{"error": gin.H{"type": reason, "message": "Request could not be completed"}}
					raw, _ := json.Marshal(payload)
					_, _ = fmt.Fprintf(c.Writer, "event: error\ndata: %s\n\n", raw)
					c.Writer.Flush()
				} else {
					writer.Commit()
				}
			}
			e.recordTrace(c, trace)
			c.Abort()
			return
		}
		a.Discarded = true
		a.ReleaseReservations()
		discarded = append(discarded, a)
		cancel(cause)
	}
	e.recordTrace(c, trace)
	payload := gin.H{"error": gin.H{"type": "group_routing_exhausted", "message": "All eligible groups are unavailable", "attempts": trace.Attempts}}
	if r.Endpoint == "messages" {
		payload["type"] = "error"
	}
	if r.Endpoint == "gemini" {
		payload["error"] = gin.H{"code": 503, "status": "UNAVAILABLE", "message": "All eligible groups are unavailable", "details": trace.Attempts}
	}
	if c.Writer.Written() {
		raw, _ := json.Marshal(payload)
		_, _ = fmt.Fprintf(c.Writer, "event: error\ndata: %s\n\n", raw)
		c.Writer.Flush()
		c.Abort()
	} else {
		c.AbortWithStatusJSON(503, payload)
	}
}

func (e *GroupRoutingExecutor) recordTrace(c *gin.Context, t *service.GroupRoutingTrace) {
	if t.SelectedGroupID != 0 {
		c.Set("group_id", t.SelectedGroupID)
	}
	c.Set("group_routing_trace", t)
	raw, _ := json.Marshal(t)
	c.Set("group_routing_trace_json", string(raw))
}
func sortRecoveryCandidates(v []service.GroupRoutingCandidate) {
	sort.SliceStable(v, func(i, j int) bool {
		if v[i].Health.OpenUntil != v[j].Health.OpenUntil {
			return v[i].Health.OpenUntil < v[j].Health.OpenUntil
		}
		return v[i].Health.FailureRate < v[j].Health.FailureRate
	})
}
func parseRoutingRetryAfter(raw string) time.Duration {
	if n, e := strconv.Atoi(raw); e == nil && n > 0 {
		return time.Duration(n) * time.Second
	}
	if t, e := http.ParseTime(raw); e == nil {
		return max(0, time.Until(t))
	}
	return 0
}
func classifyGroupRoutingResult(status int, body []byte, cause error) (reason string, retry, healthFailure bool) {
	if cause != nil {
		if errors.Is(cause, context.Canceled) {
			return "client_canceled", false, false
		}
		switch {
		case errors.Is(cause, errGroupTTFT):
			return "ttft_timeout", true, true
		case errors.Is(cause, errGroupDeadline):
			return "routing_deadline", true, true
		case errors.Is(cause, errGroupTotal):
			return "total_timeout", true, true
		default:
			return "conn_error", true, true
		}
	}
	code := strings.ToLower(gjson.GetBytes(body, "error.code").String() + " " + gjson.GetBytes(body, "error.type").String() + " " + gjson.GetBytes(body, "error.message").String() + " " + gjson.GetBytes(body, "code").String() + " " + gjson.GetBytes(body, "message").String())
	if service.GroupRoutingSafetyRefusal(body) {
		return "content_refused", false, false
	}
	for _, stop := range []string{"moderation", "content_policy", "content_filter", "safety", "api_key", "api key", "insufficient_balance", "insufficient account balance", "user_rpm", "user account"} {
		if strings.Contains(code, stop) {
			return "request_rejected", false, false
		}
	}
	if strings.Contains(code, "subscription") || strings.Contains(code, "usage_limit_exceeded") || strings.Contains(code, "group_rpm") || strings.Contains(code, "daily limit") || strings.Contains(code, "weekly limit") || strings.Contains(code, "monthly limit") {
		return "group_quota", true, false
	}
	if status == 429 {
		return "rate_limited", true, true
	}
	if status >= 500 {
		return "upstream_5xx", true, true
	}
	if (status == 401 || status == 403) && (strings.Contains(code, "authentication") || strings.Contains(code, "insufficient_quota") || strings.Contains(code, "account")) {
		return "account_unavailable", true, true
	}
	if status == 404 && (strings.Contains(code, "model") || strings.Contains(code, "support")) {
		return "model_unsupported", true, false
	}
	if status >= 400 {
		return "request_rejected", false, false
	}
	if gjson.GetBytes(body, "error").Exists() {
		return "upstream_error", true, true
	}
	return "success", false, false
}
