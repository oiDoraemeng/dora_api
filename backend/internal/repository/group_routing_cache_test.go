package repository

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestGroupRoutingRedisAtomicProbeAndReset(t *testing.T) {
	srv := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: srv.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	store := &groupRoutingCache{rdb: client}
	ctx := context.Background()
	key := service.GroupHealthKey{GroupID: 7, Model: "gpt-test", Endpoint: "responses", Stream: true}
	cfg := (config.GroupRoutingHealthConfig{}).WithDefaults()
	for i := 0; i < 3; i++ {
		require.NoError(t, store.Update(ctx, service.GroupHealthUpdate{Key: key, Sample: service.GroupHealthSample{At: time.Now().UnixMilli(), Seconds: 60, Failed: true}}, cfg))
	}
	record, err := store.Read(ctx, key)
	require.NoError(t, err)
	require.Equal(t, "open", record.State)
	require.Len(t, record.Samples, 3)
	var won atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			other := &groupRoutingCache{rdb: client}
			ok, e := other.Probe(ctx, key, 0, time.Minute, true)
			if e == nil && ok {
				won.Add(1)
			}
		}()
	}
	wg.Wait()
	require.Equal(t, int32(1), won.Load())
	require.NoError(t, store.Reset(ctx, key))
	require.NoError(t, store.Update(ctx, service.GroupHealthUpdate{Key: key, Generation: 0, Sample: service.GroupHealthSample{At: time.Now().UnixMilli(), Seconds: 60, Failed: true}}, cfg))
	record, err = store.Read(ctx, key)
	require.NoError(t, err)
	require.Equal(t, int64(1), record.Generation)
	require.Equal(t, "closed", record.State)
	require.Empty(t, record.Samples)
	require.NoError(t, store.Update(ctx, service.GroupHealthUpdate{Key: key, Generation: 1, CooldownUntil: time.Now().Add(time.Minute).UnixMilli(), Sample: service.GroupHealthSample{At: time.Now().UnixMilli(), Seconds: 1, Failed: true}}, cfg))
	ok, err := store.Probe(ctx, key, 1, time.Minute, true)
	require.NoError(t, err)
	require.False(t, ok, "forced probes must respect Retry-After")
}

func TestGroupRoutingRedisWindowUnionAndRecovery(t *testing.T) {
	srv := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: srv.Addr()})
	defer client.Close()
	store := &groupRoutingCache{rdb: client}
	ctx := context.Background()
	key := service.GroupHealthKey{GroupID: 1, Model: "m"}
	cfg := (config.GroupRoutingHealthConfig{}).WithDefaults()
	now := time.Now()
	for i := 0; i < 60; i++ {
		require.NoError(t, store.Update(ctx, service.GroupHealthUpdate{Key: key, Sample: service.GroupHealthSample{At: now.Add(time.Duration(i-60) * time.Minute).UnixMilli(), Seconds: 2}}, cfg))
	}
	r, err := store.Read(ctx, key)
	require.NoError(t, err)
	require.Len(t, r.Samples, 50)
	for i := 0; i < 3; i++ {
		require.NoError(t, store.Update(ctx, service.GroupHealthUpdate{Key: key, Sample: service.GroupHealthSample{At: now.UnixMilli(), Seconds: 60, Failed: true}}, cfg))
	}
	ok, err := store.Probe(ctx, key, 0, time.Minute, true)
	require.NoError(t, err)
	require.True(t, ok)
	for i := 0; i < 2; i++ {
		require.NoError(t, store.Update(ctx, service.GroupHealthUpdate{Key: key, Sample: service.GroupHealthSample{At: now.UnixMilli(), Seconds: 1}}, cfg))
	}
	r, err = store.Read(ctx, key)
	require.NoError(t, err)
	require.Equal(t, "closed", r.State)
	require.Len(t, r.Samples, 1)
}
