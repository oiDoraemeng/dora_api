package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type groupRoutingCache struct{ rdb *redis.Client }

func (c *apiKeyCache) GroupRoutingStore() service.GroupRoutingStore {
	return &groupRoutingCache{rdb: c.rdb}
}
func routingKeys(k service.GroupHealthKey) (string, string, string) {
	base := fmt.Sprintf("group_routing:{%d}:%s", k.GroupID, k.ID())
	return base + ":state", base + ":samples", fmt.Sprintf("group_routing:{%d}:index", k.GroupID)
}
func routingPriorKey(k service.GroupHealthKey) string {
	return fmt.Sprintf("group_routing:{%d}:prior:%s:%t", k.GroupID, k.Endpoint, k.Stream)
}

func (c *groupRoutingCache) Read(ctx context.Context, k service.GroupHealthKey) (service.GroupHealthRecord, error) {
	a, b, _ := routingKeys(k)
	p := c.rdb.Pipeline()
	state := p.Get(ctx, a)
	prior := p.Get(ctx, routingPriorKey(k))
	samples := p.ZRange(ctx, b, 0, -1)
	_, err := p.Exec(ctx)
	if err != nil && err != redis.Nil {
		return service.GroupHealthRecord{}, err
	}
	r := service.GroupHealthRecord{Key: k}
	if v, e := state.Result(); e == nil {
		// The index owns the exact int64 key. Lua's JSON encoder can serialize
		// large IDs in exponent notation, so never round-trip the key through Lua.
		state := struct {
			*service.GroupHealthRecord
			Key json.RawMessage `json:"key"`
		}{GroupHealthRecord: &r}
		if e = json.Unmarshal([]byte(v), &state); e != nil {
			return r, e
		}
	}
	if r.Mean <= 0 {
		r.Mean, _ = strconv.ParseFloat(prior.Val(), 64)
	}
	for _, v := range samples.Val() {
		var sample struct {
			service.GroupHealthSample
			ID string `json:"id"`
		}
		if e := json.Unmarshal([]byte(v), &sample); e != nil {
			return r, e
		}
		r.Samples = append(r.Samples, sample.GroupHealthSample)
	}
	return r, nil
}

var groupHealthUpdateScript = redis.NewScript(`
local raw=redis.call('GET',KEYS[1])
local r={generation=0,failures=0,backoff=0,state='closed',probe_success=0,mean=0,retry_after=0}
if raw then r=cjson.decode(raw) end
if tonumber(r.generation or 0)~=tonumber(ARGV[1]) then return 0 end
local s=cjson.decode(ARGV[2])
redis.call('ZADD',KEYS[2],s.at,ARGV[2])
local tail=redis.call('ZREVRANGE',KEYS[2],tonumber(ARGV[4])-1,tonumber(ARGV[4])-1,'WITHSCORES')
local cutoff=s.at-tonumber(ARGV[3])*1000
if #tail>0 then
 cutoff=math.min(cutoff,tonumber(tail[2]))
 redis.call('ZREMRANGEBYSCORE',KEYS[2],'-inf','('..cutoff)
end
r.key=cjson.decode(ARGV[5])
r.mean=tonumber(r.mean or 0)
if r.mean<=0 then r.mean=s.seconds else r.mean=r.mean*0.95+s.seconds*0.05 end
local prior=tonumber(redis.call('GET',KEYS[4]) or '0')
if prior<=0 then prior=s.seconds else prior=prior*0.95+s.seconds*0.05 end
redis.call('SET',KEYS[4],tostring(prior),'EX',86400)
r.retry_after=math.max(tonumber(r.retry_after or 0),tonumber(ARGV[6]))
if s.failed then r.failures=tonumber(r.failures or 0)+1;r.probe_success=0 else
 r.failures=0
 if r.state=='half-open' then
  r.probe_success=tonumber(r.probe_success or 0)+1
  if r.probe_success>=tonumber(ARGV[11]) then
   r.state='closed';r.backoff=0;r.open_until=0
   redis.call('DEL',KEYS[2]);redis.call('ZADD',KEYS[2],s.at,ARGV[2])
  end
 end
end
local values=redis.call('ZRANGE',KEYS[2],0,-1)
local failed=0
for _,v in ipairs(values) do if cjson.decode(v).failed then failed=failed+1 end end
if s.failed and (r.state=='half-open' or r.failures>=tonumber(ARGV[7]) or (#values>=tonumber(ARGV[8]) and failed/#values>=tonumber(ARGV[9]))) then
 local cooldown=math.min(tonumber(ARGV[10]),tonumber(ARGV[12])*2^tonumber(r.backoff or 0))
 r.backoff=tonumber(r.backoff or 0)+1;r.state='open';r.open_until=s.at+cooldown*1000
end
r.probe_until=0
redis.call('SET',KEYS[1],cjson.encode(r),'EX',86400)
redis.call('EXPIRE',KEYS[2],86400)
redis.call('SADD',KEYS[3],ARGV[5]);redis.call('EXPIRE',KEYS[3],86400)
return 1
`)

func (c *groupRoutingCache) Update(ctx context.Context, u service.GroupHealthUpdate, cfg config.GroupRoutingHealthConfig) error {
	a, b, index := routingKeys(u.Key)
	sample, _ := json.Marshal(struct {
		service.GroupHealthSample
		ID string `json:"id"`
	}{u.Sample, uuid.NewString()})
	key, _ := json.Marshal(u.Key)
	return groupHealthUpdateScript.Run(ctx, c.rdb, []string{a, b, index, routingPriorKey(u.Key)}, u.Generation, string(sample), cfg.WindowSeconds, cfg.WindowSamples, string(key), u.CooldownUntil, cfg.ConsecutiveFailures, cfg.MinSamples, cfg.FailureRate, cfg.MaxCooldownSeconds, cfg.RecoverySuccesses, cfg.CooldownSeconds).Err()
}

var groupHealthProbeScript = redis.NewScript(`
local raw=redis.call('GET',KEYS[1]);local r={generation=0,state='closed'}
if raw then r=cjson.decode(raw) end
local t=redis.call('TIME');local now=tonumber(t[1])*1000+math.floor(tonumber(t[2])/1000)
if tonumber(r.generation or 0)~=tonumber(ARGV[1]) or tonumber(r.retry_after or 0)>now or tonumber(r.probe_until or 0)>now then return 0 end
if ARGV[3]=='0' and tonumber(r.open_until or 0)>now then return 0 end
if ARGV[3]=='1' then
 if tonumber(r.force_after or 0)>now then return 0 end
 r.force_after=now+math.min(30000,tonumber(ARGV[2]))
end
r.state='half-open';r.probe_until=now+tonumber(ARGV[2]);redis.call('SET',KEYS[1],cjson.encode(r),'EX',86400);return 1
`)

func (c *groupRoutingCache) Probe(ctx context.Context, k service.GroupHealthKey, g int64, ttl time.Duration, force bool) (bool, error) {
	a, _, _ := routingKeys(k)
	forced := 0
	if force {
		forced = 1
	}
	v, e := groupHealthProbeScript.Run(ctx, c.rdb, []string{a}, g, ttl.Milliseconds(), forced).Int()
	return v == 1, e
}

var groupHealthResetScript = redis.NewScript(`
local raw=redis.call('GET',KEYS[1]);local g=0;if raw then g=tonumber(cjson.decode(raw).generation or 0) end
redis.call('SET',KEYS[1],cjson.encode({generation=g+1,state='closed',key=cjson.decode(ARGV[1])}),'EX',86400);redis.call('DEL',KEYS[2]);return 1
`)

func (c *groupRoutingCache) Reset(ctx context.Context, k service.GroupHealthKey) error {
	a, b, _ := routingKeys(k)
	key, _ := json.Marshal(k)
	return groupHealthResetScript.Run(ctx, c.rdb, []string{a, b}, string(key)).Err()
}
func (c *groupRoutingCache) List(ctx context.Context, id int64) ([]service.GroupHealthKey, error) {
	v, e := c.rdb.SMembers(ctx, fmt.Sprintf("group_routing:{%d}:index", id)).Result()
	if e != nil {
		return nil, e
	}
	out := []service.GroupHealthKey{}
	for _, item := range v {
		var k service.GroupHealthKey
		if e = json.Unmarshal([]byte(item), &k); e != nil {
			return nil, e
		}
		out = append(out, k)
	}
	return out, nil
}
func (c *groupRoutingCache) GetAffinity(ctx context.Context, key string) (int64, error) {
	v, e := c.rdb.Get(ctx, "group_routing:affinity:"+key).Result()
	if e == redis.Nil {
		return 0, nil
	}
	if e != nil {
		return 0, e
	}
	return strconv.ParseInt(v, 10, 64)
}
func (c *groupRoutingCache) SetAffinity(ctx context.Context, key string, id int64, ttl time.Duration) error {
	return c.rdb.Set(ctx, "group_routing:affinity:"+key, id, ttl).Err()
}
