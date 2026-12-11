package service

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/tidwall/gjson"
)

type GroupRoutingOptions struct {
	FirstTokenTimeout, TotalTimeout, Deadline                                               time.Duration
	MaxSwitches                                                                             int
	SpeedWeight, TTFTFloor, RateFloor, HysteresisMargin, TieBand, TTFTCap, ExplorationRatio float64
	Keepalive                                                                               bool
}

func ResolveGroupRoutingOptions(config APIKeyGroupRouting, model string, stream bool) GroupRoutingOptions {
	p := config.Params
	seconds := func(v *float64, fallback float64) time.Duration {
		if v != nil {
			fallback = *v
		}
		return time.Duration(fallback * float64(time.Second))
	}
	value := func(v *float64, fallback float64) float64 {
		if v != nil {
			return *v
		}
		return fallback
	}
	o := GroupRoutingOptions{FirstTokenTimeout: seconds(p.FirstTokenTimeout, 60), TotalTimeout: seconds(p.TotalTimeout, 300), Deadline: seconds(p.Deadline, 120), MaxSwitches: 2,
		SpeedWeight: value(p.SpeedWeight, .5), TTFTFloor: value(p.TTFTFloor, 1), RateFloor: value(p.RateFloor, .01), HysteresisMargin: value(p.HysteresisMargin, .05), TieBand: value(p.TieBand, .05), ExplorationRatio: value(p.ExplorationRatio, .05), Keepalive: p.Keepalive}
	if v, ok := p.ModelTimeouts[model]; ok {
		o.FirstTokenTimeout = time.Duration(v * float64(time.Second))
	}
	if p.MaxSwitches != nil {
		o.MaxSwitches = *p.MaxSwitches
	}
	o.TTFTCap = value(p.TTFTCap, o.FirstTokenTimeout.Seconds()*.5)
	if !stream {
		o.FirstTokenTimeout = 0
		if p.Deadline == nil {
			o.Deadline = o.TotalTimeout
		}
	}
	return o
}

func validateGroupRoutingParams(p domain.GroupRoutingParams) error {
	fields := []struct {
		name     string
		v        *float64
		min, max float64
	}{
		{"first_token_timeout", p.FirstTokenTimeout, .01, 3600}, {"total_timeout", p.TotalTimeout, .01, 3600}, {"deadline", p.Deadline, .01, 3600},
		{"speed_weight", p.SpeedWeight, 0, 1}, {"ttft_floor", p.TTFTFloor, .001, 3600}, {"rate_floor", p.RateFloor, .000001, 1000},
		{"hysteresis_margin", p.HysteresisMargin, 0, 10}, {"tie_band", p.TieBand, 0, 10}, {"ttft_cap", p.TTFTCap, .001, 3600}, {"exploration_ratio", p.ExplorationRatio, 0, 1},
	}
	for _, f := range fields {
		if f.v != nil && (math.IsNaN(*f.v) || math.IsInf(*f.v, 0) || *f.v < f.min || *f.v > f.max) {
			return fmt.Errorf("invalid %s", f.name)
		}
	}
	if p.MaxSwitches != nil && (*p.MaxSwitches < 0 || *p.MaxSwitches > 31) {
		return fmt.Errorf("max_switches must be between 0 and 31")
	}
	if len(p.ModelTimeouts) > 100 {
		return fmt.Errorf("too many model timeout overrides")
	}
	for model, v := range p.ModelTimeouts {
		if strings.TrimSpace(model) == "" || len(model) > 200 || math.IsNaN(v) || math.IsInf(v, 0) || v < .01 || v > 3600 {
			return fmt.Errorf("invalid model timeout")
		}
	}
	return nil
}

// GroupRoutingRequest is immutable except for the request-level RPM admission flag.
type GroupRoutingRequest struct {
	Key                                     *APIKey
	Body                                    []byte
	Model, Endpoint, Session, ForcePlatform string
	Stream                                  bool
	Options                                 GroupRoutingOptions
	PricingAt                               time.Time
	mu                                      sync.Mutex
	userRPM                                 bool
}

type groupRoutingRequestKey struct{}
type groupRoutingAttemptKey struct{}

func WithGroupRoutingRequest(ctx context.Context, r *GroupRoutingRequest) context.Context {
	return context.WithValue(ctx, groupRoutingRequestKey{}, r)
}
func GroupRoutingRequestFromContext(ctx context.Context) *GroupRoutingRequest {
	r, _ := ctx.Value(groupRoutingRequestKey{}).(*GroupRoutingRequest)
	return r
}
func WithGroupRoutingAttempt(ctx context.Context, a *GroupRoutingAttempt) context.Context {
	return context.WithValue(ctx, groupRoutingAttemptKey{}, a)
}
func GroupRoutingAttemptFromContext(ctx context.Context) *GroupRoutingAttempt {
	a, _ := ctx.Value(groupRoutingAttemptKey{}).(*GroupRoutingAttempt)
	return a
}

// SmartRoutingEndpoint excludes stateful/task endpoints and provider-owned cache/continuation IDs.
func SmartRoutingEndpoint(req *http.Request, body []byte) (string, bool) {
	if req.Method != http.MethodPost || !gjson.ValidBytes(body) {
		return "", false
	}
	for _, field := range []string{"previous_response_id", "cachedContent", "cached_content"} {
		v := gjson.GetBytes(body, field)
		if v.Exists() && v.String() != "" {
			return "", false
		}
	}
	if gjson.GetBytes(body, "background").Bool() {
		return "", false
	}
	path := strings.TrimSuffix(req.URL.Path, "/")
	switch path {
	case "/v1/messages", "/messages", "/antigravity/v1/messages":
		return "messages", true
	case "/v1/chat/completions", "/chat/completions":
		return "chat_completions", true
	case "/v1/responses", "/responses", "/backend-api/codex/responses":
		if HasCompactionTriggerInInput(body) {
			return "", false
		}
		return "responses", true
	}
	if strings.Contains(path, "/v1beta/models/") && (strings.HasSuffix(path, ":generateContent") || strings.HasSuffix(path, ":streamGenerateContent")) {
		return "gemini", true
	}
	return "", false
}

// GroupRoutingContentSessionSeed keeps a conversation on its group as messages
// are appended. Only the digest leaves the request; prompts are never persisted.
func GroupRoutingContentSessionSeed(body []byte, endpoint string, keyID int64) string {
	if endpoint == "gemini" {
		return GenerateGeminiContentSessionHash(keyID, gjson.GetBytes(body, "model").String(), body)
	}
	anchor := ""
	if endpoint == "responses" {
		input := gjson.GetBytes(body, "input")
		if input.Type == gjson.String {
			anchor = input.String()
		} else {
			for _, message := range input.Array() {
				if message.Get("role").String() == "user" {
					anchor = message.Get("content").Raw
					break
				}
			}
		}
	} else {
		for _, message := range gjson.GetBytes(body, "messages").Array() {
			if message.Get("role").String() == "user" {
				anchor = message.Get("content").Raw
				break
			}
		}
	}
	if anchor == "" {
		return ""
	}
	return fmt.Sprintf("%d:%s:%s:%s:%s", keyID, endpoint, gjson.GetBytes(body, "system").Raw, gjson.GetBytes(body, "instructions").Raw, anchor)
}

type GroupRoutingAttempt struct {
	Request       *GroupRoutingRequest
	GroupID       int64
	Rate          float64
	Trace         *GroupRoutingTrace
	mu            sync.Mutex
	Tasks         []UsageRecordTask
	Releases      []func()
	Started       time.Time
	FirstContent  time.Time
	Cancel        context.CancelCauseFunc
	StartHook     func()
	Expired       bool
	Group         *Group
	ContextValues map[string]any
	Discarded     bool
}

func (s *APIKeyService) ResolveRoutingRate(ctx context.Context, key *APIKey, group *Group, at time.Time) (float64, error) {
	rate := group.RateMultiplier
	if s.userGroupRateRepo != nil {
		v, err := s.userGroupRateRepo.GetByUserAndGroup(ctx, key.UserID, group.ID)
		if err != nil {
			return 0, err
		}
		if v != nil {
			rate = *v
		}
	}
	rate *= group.PeakMultiplierAt(at)
	if math.IsNaN(rate) || math.IsInf(rate, 0) || rate < 0 {
		return 0, fmt.Errorf("invalid group rate")
	}
	if key.MaxRateMultiplier != nil && rate > *key.MaxRateMultiplier {
		return 0, fmt.Errorf("max_rate_multiplier exceeded")
	}
	return rate, nil
}

func (s *APIKeyService) PrepareRoutingAttempt(ctx context.Context, resolved *APIKey) (*APIKey, error) {
	a := GroupRoutingAttemptFromContext(ctx)
	if a == nil {
		if resolved.MaxRateMultiplier != nil && resolved.Group != nil {
			if _, err := s.ResolveRoutingRate(ctx, resolved, resolved.Group, time.Now()); err != nil {
				return nil, err
			}
			copyKey, group := *resolved, *resolved.Group
			group.FallbackGroupID, group.FallbackGroupIDOnInvalidRequest = nil, nil
			copyKey.Group = &group
			return &copyKey, nil
		}
		return resolved, nil
	}
	if resolved.Group == nil || resolved.Group.ID != a.GroupID {
		return nil, fmt.Errorf("routing group changed")
	}
	rate, err := s.ResolveRoutingRate(ctx, resolved, resolved.Group, a.Request.PricingAt)
	if err != nil {
		return nil, err
	}
	a.Rate = rate
	group := *resolved.Group
	group.FallbackGroupID = nil
	group.FallbackGroupIDOnInvalidRequest = nil
	copyKey := *resolved
	copyKey.Group = &group
	a.Group = &group
	return &copyKey, nil
}

func (a *GroupRoutingAttempt) MarkContent() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.Expired {
		return false
	}
	if a.FirstContent.IsZero() {
		a.FirstContent = time.Now()
	}
	return true
}
func (a *GroupRoutingAttempt) ExpireBeforeContent(err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.FirstContent.IsZero() {
		a.Expired = true
		a.Cancel(err)
	}
}
func (a *GroupRoutingAttempt) CancelAttempt(err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.FirstContent.IsZero() {
		a.Expired = true
	}
	a.Cancel(err)
}

func (a *GroupRoutingAttempt) Start() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.Started.IsZero() {
		a.Started = time.Now()
		if a.StartHook != nil {
			a.StartHook()
		}
	}
}
func (a *GroupRoutingAttempt) BufferUsage(task UsageRecordTask) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.Tasks = append(a.Tasks, task)
}
func (a *GroupRoutingAttempt) ContentStarted() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return !a.FirstContent.IsZero()
}

func (a *GroupRoutingAttempt) ContentLatency() time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.Started.IsZero() || a.FirstContent.IsZero() {
		return 0
	}
	return a.FirstContent.Sub(a.Started)
}
func (a *GroupRoutingAttempt) RunUsageTasks() {
	defer a.ReleaseReservations()
	a.mu.Lock()
	tasks := append([]UsageRecordTask(nil), a.Tasks...)
	a.Tasks = nil
	a.mu.Unlock()
	ctx, cancel := context.WithTimeout(WithGroupRoutingAttempt(context.Background(), a), 10*time.Second)
	defer cancel()
	for _, task := range tasks {
		task(ctx)
	}
}

// Account RPM stays group-scoped; user RPM is admitted once across group attempts.
func groupRoutingAdmitUserRPM(ctx context.Context) bool {
	r := GroupRoutingRequestFromContext(ctx)
	if r == nil {
		return true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.userRPM {
		return false
	}
	r.userRPM = true
	return true
}

type GroupRoutingTrace struct {
	Model           string                     `json:"model"`
	Endpoint        string                     `json:"endpoint"`
	Mode            string                     `json:"mode"`
	Candidates      []GroupRoutingCandidate    `json:"candidates"`
	Attempts        []GroupRoutingAttemptTrace `json:"attempts"`
	SelectedGroupID int64                      `json:"selected_group_id,omitempty"`
	Degraded        bool                       `json:"degraded,omitempty"`
}
type GroupRoutingAttemptTrace struct {
	GroupID    int64   `json:"group_id"`
	DurationMS int64   `json:"duration_ms"`
	TTFTMS     int64   `json:"ttft_ms,omitempty"`
	Reason     string  `json:"reason"`
	Status     int     `json:"status"`
	Rate       float64 `json:"rate"`
}

func RoutingTraceFromContext(ctx context.Context) *GroupRoutingTrace {
	if a := GroupRoutingAttemptFromContext(ctx); a != nil {
		return a.Trace
	}
	return nil
}

func (a *GroupRoutingAttempt) BufferUsageWithRelease(task UsageRecordTask, release func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.Tasks = append(a.Tasks, task)
	a.Releases = append(a.Releases, release)
}
func (a *GroupRoutingAttempt) ReleaseReservations() {
	a.mu.Lock()
	releases := a.Releases
	a.Releases = nil
	a.mu.Unlock()
	for _, release := range releases {
		release()
	}
}

func IsSmartAPIKeyRouting(key *APIKey) bool {
	return key != nil && domain.IsSmartRoutingMode(key.GroupRouting.Mode)
}
