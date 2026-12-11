//go:build routing_integration

package repository

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestGroupRoutingRealRedis(t *testing.T) {
	addr := os.Getenv("SUB2API_ROUTING_TEST_REDIS")
	if addr == "" {
		t.Skip("set SUB2API_ROUTING_TEST_REDIS")
	}
	client := redis.NewClient(&redis.Options{Addr: addr, Password: os.Getenv("SUB2API_ROUTING_TEST_REDIS_PASSWORD")})
	defer client.Close()
	key := service.GroupHealthKey{GroupID: time.Now().UnixNano(), Model: "routing-test", Endpoint: "responses", Stream: true}
	ctx := context.Background()
	store := &groupRoutingCache{rdb: client}
	cfg := (config.GroupRoutingHealthConfig{}).WithDefaults()
	state, samples, index := routingKeys(key)
	defer client.Del(ctx, state, samples, index, routingPriorKey(key))
	for i := 0; i < 3; i++ {
		require.NoError(t, store.Update(ctx, service.GroupHealthUpdate{Key: key, Sample: service.GroupHealthSample{At: time.Now().UnixMilli(), Seconds: 60, Failed: true}}, cfg))
	}
	record, err := store.Read(ctx, key)
	require.NoError(t, err)
	require.Equal(t, "open", record.State)
	first, err := store.Probe(ctx, key, 0, time.Minute, true)
	require.NoError(t, err)
	require.True(t, first)
	second, err := store.Probe(ctx, key, 0, time.Minute, true)
	require.NoError(t, err)
	require.False(t, second)
	require.NoError(t, store.Reset(ctx, key))
	record, err = store.Read(ctx, key)
	require.NoError(t, err)
	require.Equal(t, int64(1), record.Generation)
	require.Equal(t, "closed", record.State)
}
