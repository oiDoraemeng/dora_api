package httputil

import (
	"context"
	"sync"
	"time"
)

const DefaultUpstreamDrainTimeout = 180 * time.Second

type upstreamDrainKey struct{}
type upstreamLifecycleKey struct{}
type upstreamLifecycle struct {
	hard  context.Context
	start func()
}

// WithUpstreamLifecycle preserves explicit attempt cancellation through billing drains.
func WithUpstreamLifecycle(ctx context.Context, hard context.Context, start func()) context.Context {
	return context.WithValue(ctx, upstreamLifecycleKey{}, upstreamLifecycle{hard: hard, start: start})
}

type upstreamDrainPolicy struct {
	client  context.Context
	timeout time.Duration
}

// DetachUpstreamContext keeps billing reads alive after the client leaves. It
// records the original cancellation signal without starting a timer or changing
// existing construction-time release semantics. The transport owns the actual
// attempt lifetime and installs the bounded drain when sending the request.
func DetachUpstreamContext(ctx context.Context, timeout ...time.Duration) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	policy := upstreamDrainPolicy{client: ctx}
	if previous, ok := ctx.Value(upstreamDrainKey{}).(upstreamDrainPolicy); ok {
		policy = previous
	}
	if len(timeout) > 0 && timeout[0] > 0 {
		policy.timeout = timeout[0]
	}
	return context.WithValue(context.WithoutCancel(ctx), upstreamDrainKey{}, policy)
}

// NewUpstreamAttemptContext cancels before headers when the original client
// leaves. After accepted is called, cancellation starts a total drain budget so
// late usage remains readable. Incoming bytes do not extend that budget.
// release must run on error or response-body close.
func NewUpstreamAttemptContext(parent context.Context, defaultTimeout time.Duration) (context.Context, func(), context.CancelFunc) {
	ctx, accepted, release := newUpstreamAttemptContext(parent, defaultTimeout)
	if life, ok := parent.Value(upstreamLifecycleKey{}).(upstreamLifecycle); ok {
		if life.start != nil {
			life.start()
		}
		if life.hard != nil {
			hardCtx, cancel := context.WithCancel(ctx)
			stop := context.AfterFunc(life.hard, cancel)
			return hardCtx, accepted, func() { stop(); cancel(); release() }
		}
	}
	return ctx, accepted, release
}

func newUpstreamAttemptContext(parent context.Context, defaultTimeout time.Duration) (context.Context, func(), context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)
	policy, ok := parent.Value(upstreamDrainKey{}).(upstreamDrainPolicy)
	if !ok || policy.client.Done() == nil {
		return ctx, func() {}, cancel
	}
	timeout := policy.timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	if timeout <= 0 {
		timeout = DefaultUpstreamDrainTimeout
	}
	var mu sync.Mutex
	var timer *time.Timer
	closed := false
	headersAccepted := false
	clientCanceled := func() {
		mu.Lock()
		defer mu.Unlock()
		if closed {
			return
		}
		if !headersAccepted {
			cancel()
			return
		}
		if timer == nil {
			timer = time.AfterFunc(timeout, cancel)
		}
	}
	stop := context.AfterFunc(policy.client, clientCanceled)
	accepted := func() {
		mu.Lock()
		defer mu.Unlock()
		headersAccepted = true
		if policy.client.Err() != nil {
			cancel()
		}
	}
	return ctx, accepted, func() {
		stop()
		mu.Lock()
		closed = true
		if timer != nil {
			timer.Stop()
		}
		mu.Unlock()
		cancel()
	}
}
