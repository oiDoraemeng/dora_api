package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"sort"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
)

type GroupHealthKey struct {
	GroupID  int64  `json:"group_id"`
	Model    string `json:"model"`
	Endpoint string `json:"endpoint"`
	Stream   bool   `json:"stream"`
}

func (k GroupHealthKey) ID() string {
	s := sha256.Sum256([]byte(fmt.Sprintf("%d:%s:%s:%t", k.GroupID, k.Model, k.Endpoint, k.Stream)))
	return hex.EncodeToString(s[:16])
}

type GroupHealthSample struct {
	At      int64   `json:"at"`
	Seconds float64 `json:"seconds"`
	Failed  bool    `json:"failed"`
}
type GroupHealthRecord struct {
	Key          GroupHealthKey      `json:"key"`
	Generation   int64               `json:"generation"`
	State        string              `json:"state"`
	Failures     int                 `json:"failures"`
	OpenUntil    int64               `json:"open_until"`
	RetryAfter   int64               `json:"retry_after"`
	Backoff      int                 `json:"backoff"`
	ProbeUntil   int64               `json:"probe_until"`
	ProbeSuccess int                 `json:"probe_success"`
	ForceAfter   int64               `json:"force_after"`
	Mean         float64             `json:"mean"`
	Samples      []GroupHealthSample `json:"samples"`
}
type GroupHealthSnapshot struct {
	GroupHealthKey
	Generation    int64   `json:"generation"`
	State         string  `json:"state"`
	OpenUntil     int64   `json:"open_until"`
	RetryAfter    int64   `json:"retry_after"`
	P50           float64 `json:"p50"`
	P90           float64 `json:"p90"`
	P95           float64 `json:"p95"`
	FailureRate   float64 `json:"failure_rate"`
	EffectiveTTFT float64 `json:"ttft_eff"`
	Samples       int     `json:"samples"`
	Degraded      bool    `json:"degraded"`
}
type GroupHealthUpdate struct {
	Key           GroupHealthKey
	Generation    int64
	Sample        GroupHealthSample
	CooldownUntil int64
}

// Update and Probe must atomically read/modify one health record across instances.
type GroupRoutingStore interface {
	Read(context.Context, GroupHealthKey) (GroupHealthRecord, error)
	Update(context.Context, GroupHealthUpdate, config.GroupRoutingHealthConfig) error
	Probe(context.Context, GroupHealthKey, int64, time.Duration, bool) (bool, error)
	Reset(context.Context, GroupHealthKey) error
	List(context.Context, int64) ([]GroupHealthKey, error)
	GetAffinity(context.Context, string) (int64, error)
	SetAffinity(context.Context, string, int64, time.Duration) error
}
type GroupRoutingStoreProvider interface{ GroupRoutingStore() GroupRoutingStore }

type GroupRoutingHealthTracker struct {
	store  GroupRoutingStore
	local  *MemoryGroupRoutingStore
	Config config.GroupRoutingHealthConfig
	now    func() time.Time
}

func NewGroupRoutingHealthTracker(store GroupRoutingStore, cfg config.GroupRoutingHealthConfig) *GroupRoutingHealthTracker {
	cfg = cfg.WithDefaults()
	local := NewMemoryGroupRoutingStore()
	if store == nil {
		store = local
	}
	return &GroupRoutingHealthTracker{store: store, local: local, Config: cfg, now: time.Now}
}
func (h *GroupRoutingHealthTracker) Snapshot(ctx context.Context, k GroupHealthKey, o GroupRoutingOptions) GroupHealthSnapshot {
	r, err := h.store.Read(ctx, k)
	degraded := err != nil
	if err != nil {
		r, _ = h.local.Read(ctx, k)
	} else {
		h.local.Put(k, r)
	}
	s := summarizeGroupHealth(r, h.now(), h.Config, o)
	s.GroupHealthKey = k
	s.Degraded = degraded
	return s
}
func summarizeGroupHealth(r GroupHealthRecord, now time.Time, cfg config.GroupRoutingHealthConfig, o GroupRoutingOptions) GroupHealthSnapshot {
	s := GroupHealthSnapshot{Generation: r.Generation, State: r.State, OpenUntil: r.OpenUntil, RetryAfter: r.RetryAfter, Samples: len(r.Samples)}
	if s.State == "" {
		s.State = "closed"
	}
	if s.State == "open" && now.UnixMilli() >= s.OpenUntil {
		s.State = "half-open"
	}
	prior := r.Mean
	if prior <= 0 {
		prior = cfg.PriorSeconds
	}
	type weighted struct{ v, w float64 }
	values := []weighted{}
	total, fail := 0., 0.
	for _, sample := range r.Samples {
		w := math.Exp2(-math.Max(0, float64(now.UnixMilli()-sample.At)/1000) / cfg.HalfLifeSeconds)
		values = append(values, weighted{sample.Seconds, w})
		total += w
		if sample.Failed {
			fail += w
		}
	}
	if total < float64(cfg.MinSamples) {
		w := float64(cfg.MinSamples) - total
		values = append(values, weighted{prior, w})
		total += w
	}
	sort.Slice(values, func(i, j int) bool { return values[i].v < values[j].v })
	quantile := func(p float64) float64 {
		sum := 0.
		for _, v := range values {
			sum += v.w
			if sum >= p*total {
				return v.v
			}
		}
		return prior
	}
	s.P50, s.P90, s.P95 = quantile(.5), quantile(.9), quantile(.95)
	sampleWeight := 0.
	for _, v := range r.Samples {
		sampleWeight += math.Exp2(-math.Max(0, float64(now.UnixMilli()-v.At)/1000) / cfg.HalfLifeSeconds)
	}
	if sampleWeight > 0 {
		s.FailureRate = fail / sampleWeight
	}
	penalty := o.FirstTokenTimeout.Seconds()
	if penalty <= 0 {
		penalty = o.TotalTimeout.Seconds()
	}
	s.EffectiveTTFT = math.Max(o.TTFTFloor, .7*s.P50+.3*s.P90) + s.FailureRate*penalty
	return s
}
func (h *GroupRoutingHealthTracker) Record(ctx context.Context, k GroupHealthKey, generation int64, seconds float64, failed bool, retryAfter time.Duration) {
	u := GroupHealthUpdate{Key: k, Generation: generation, Sample: GroupHealthSample{At: h.now().UnixMilli(), Seconds: seconds, Failed: failed}}
	if retryAfter > 0 {
		u.CooldownUntil = h.now().Add(retryAfter).UnixMilli()
	}
	if err := h.store.Update(ctx, u, h.Config); err != nil {
		_ = h.local.Update(ctx, u, h.Config)
	}
}
func (h *GroupRoutingHealthTracker) Probe(ctx context.Context, k GroupHealthKey, generation int64, ttl time.Duration, force bool) bool {
	ok, err := h.store.Probe(ctx, k, generation, ttl, force)
	if err != nil {
		ok, _ = h.local.Probe(ctx, k, generation, ttl, force)
	}
	return ok
}
func (h *GroupRoutingHealthTracker) Reset(ctx context.Context, k GroupHealthKey) error {
	if err := h.store.Reset(ctx, k); err != nil {
		return err
	}
	if h.store == h.local {
		return nil
	}
	return h.local.Reset(ctx, k)
}
func (h *GroupRoutingHealthTracker) List(ctx context.Context, id int64) ([]GroupHealthKey, error) {
	return h.store.List(ctx, id)
}
func (h *GroupRoutingHealthTracker) Affinity(ctx context.Context, key string) int64 {
	v, e := h.store.GetAffinity(ctx, key)
	if e != nil {
		v, _ = h.local.GetAffinity(ctx, key)
	}
	return v
}
func (h *GroupRoutingHealthTracker) Bind(ctx context.Context, key string, id int64) {
	if e := h.store.SetAffinity(ctx, key, id, time.Hour); e != nil {
		_ = h.local.SetAffinity(ctx, key, id, time.Hour)
	}
}

type MemoryGroupRoutingStore struct {
	mu       sync.Mutex
	records  map[string]GroupHealthRecord
	updated  map[string]time.Time
	affinity map[string]struct {
		id    int64
		until time.Time
	}
}

func NewMemoryGroupRoutingStore() *MemoryGroupRoutingStore {
	return &MemoryGroupRoutingStore{records: map[string]GroupHealthRecord{}, updated: map[string]time.Time{}, affinity: map[string]struct {
		id    int64
		until time.Time
	}{}}
}
func (m *MemoryGroupRoutingStore) Put(k GroupHealthKey, r GroupHealthRecord) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.records[k.ID()] = r
	m.touch(k.ID())
}
func (m *MemoryGroupRoutingStore) Read(_ context.Context, k GroupHealthKey) (GroupHealthRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.records[k.ID()]
	if last, ok := m.updated[k.ID()]; ok && time.Since(last) > 5*time.Minute {
		delete(m.records, k.ID())
		delete(m.updated, k.ID())
		r = GroupHealthRecord{}
	}
	r.Key = k
	if r.Mean <= 0 {
		for _, prior := range m.records {
			if prior.Key.GroupID == k.GroupID && prior.Key.Endpoint == k.Endpoint && prior.Key.Stream == k.Stream && prior.Mean > 0 {
				r.Mean = prior.Mean
				break
			}
		}
	}
	r.Samples = append([]GroupHealthSample(nil), r.Samples...)
	return r, nil
}
func ApplyGroupHealthUpdate(r GroupHealthRecord, u GroupHealthUpdate, cfg config.GroupRoutingHealthConfig) GroupHealthRecord {
	if r.Generation != u.Generation {
		return r
	}
	r.Key = u.Key
	r.Samples = append(r.Samples, u.Sample)
	cutoff := u.Sample.At - int64(cfg.WindowSeconds*1000)
	remove := 0
	for remove < len(r.Samples)-cfg.WindowSamples && r.Samples[remove].At < cutoff {
		remove++
	}
	r.Samples = append([]GroupHealthSample(nil), r.Samples[remove:]...)
	if r.Mean <= 0 {
		r.Mean = u.Sample.Seconds
	} else {
		r.Mean = .95*r.Mean + .05*u.Sample.Seconds
	}
	if u.CooldownUntil > r.RetryAfter {
		r.RetryAfter = u.CooldownUntil
	}
	failedCount := 0
	for _, sample := range r.Samples {
		if sample.Failed {
			failedCount++
		}
	}
	if u.Sample.Failed {
		r.Failures++
		r.ProbeSuccess = 0
	} else {
		r.Failures = 0
		if r.State == "half-open" {
			r.ProbeSuccess++
			if r.ProbeSuccess >= cfg.RecoverySuccesses {
				r.State = "closed"
				r.Backoff = 0
				r.OpenUntil = 0
				r.Samples = []GroupHealthSample{u.Sample}
			}
		}
	}
	trip := u.Sample.Failed && (r.State == "half-open" || r.Failures >= cfg.ConsecutiveFailures || (len(r.Samples) >= cfg.MinSamples && float64(failedCount)/float64(len(r.Samples)) >= cfg.FailureRate))
	if trip {
		delay := math.Min(cfg.MaxCooldownSeconds, cfg.CooldownSeconds*math.Pow(2, float64(r.Backoff)))
		r.Backoff++
		r.State = "open"
		r.OpenUntil = u.Sample.At + int64(delay*1000)
	}
	if r.State == "" {
		r.State = "closed"
	}
	r.ProbeUntil = 0
	return r
}
func (m *MemoryGroupRoutingStore) Update(_ context.Context, u GroupHealthUpdate, c config.GroupRoutingHealthConfig) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.records[u.Key.ID()] = ApplyGroupHealthUpdate(m.records[u.Key.ID()], u, c)
	m.touch(u.Key.ID())
	return nil
}
func (m *MemoryGroupRoutingStore) Probe(_ context.Context, k GroupHealthKey, generation int64, ttl time.Duration, force bool) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.records[k.ID()]
	now := time.Now().UnixMilli()
	if r.Generation != generation || r.RetryAfter > now || r.ProbeUntil > now || (!force && r.OpenUntil > now) || (force && r.ForceAfter > now) {
		return false, nil
	}
	if force {
		r.ForceAfter = now + min(int64(30000), ttl.Milliseconds())
	}
	r.State = "half-open"
	r.ProbeUntil = now + ttl.Milliseconds()
	m.records[k.ID()] = r
	m.touch(k.ID())
	return true, nil
}
func (m *MemoryGroupRoutingStore) Reset(_ context.Context, k GroupHealthKey) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	old := m.records[k.ID()]
	m.records[k.ID()] = GroupHealthRecord{Key: k, State: "closed", Generation: old.Generation + 1}
	m.touch(k.ID())
	return nil
}
func (m *MemoryGroupRoutingStore) List(_ context.Context, id int64) ([]GroupHealthKey, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []GroupHealthKey{}
	for _, r := range m.records {
		if r.Key.GroupID == id {
			out = append(out, r.Key)
		}
	}
	return out, nil
}
func (m *MemoryGroupRoutingStore) GetAffinity(_ context.Context, k string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v := m.affinity[k]
	if time.Now().After(v.until) {
		delete(m.affinity, k)
		return 0, nil
	}
	return v.id, nil
}
func (m *MemoryGroupRoutingStore) SetAffinity(_ context.Context, k string, id int64, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.affinity) >= 4096 {
		for key, value := range m.affinity {
			if time.Now().After(value.until) {
				delete(m.affinity, key)
			}
		}
		if len(m.affinity) >= 4096 {
			for key := range m.affinity {
				delete(m.affinity, key)
				break
			}
		}
	}
	m.affinity[k] = struct {
		id    int64
		until time.Time
	}{id, time.Now().Add(ttl)}
	return nil
}

// The local store is only a bounded, short-lived fallback during Redis outages.
// Call with mu held. Shared Redis windows retain their configured union.
func (m *MemoryGroupRoutingStore) touch(key string) {
	m.updated[key] = time.Now()
	if len(m.records) <= 4096 {
		return
	}
	oldest := key
	for candidate, at := range m.updated {
		if at.Before(m.updated[oldest]) {
			oldest = candidate
		}
	}
	delete(m.records, oldest)
	delete(m.updated, oldest)
}
