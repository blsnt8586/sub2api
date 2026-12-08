package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/redis/go-redis/v9"
)

func providerHealthDigest(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}
func providerHealthAccountKey(id int64, generation string) string {
	return fmt.Sprintf("provider_health:v2:account:%d:%s", id, providerHealthDigest(generation))
}
func providerHealthAvoidKey(session string) string { return "provider_health:v2:avoid:" + session }
func providerHealthDegradedAvoidKey(session string) string {
	return providerHealthAvoidKey(session) + ":degraded"
}

func providerUserRotationKey(user string) string { return "provider_health:v3:rotation:" + user }

// Sorted failure evidence, per-request deduplication, and success fences live in
// Redis together. Independent gateway replicas cannot lose increments or let a
// late completion of an older request reset a newer failure streak.
var observeProviderHealthScript = redis.NewScript(`
local now, started, window, avoid, timedout, failed, avoidsession = tonumber(ARGV[1]),tonumber(ARGV[2]),tonumber(ARGV[3]),tonumber(ARGV[4]),tonumber(ARGV[11]),tonumber(ARGV[6]),tonumber(ARGV[12])
local cutoff=now-window
local function rotateOrAvoid(exclusions)
  if ARGV[14]=='1' then
    -- A pending switch is consumed by a successful sticky handover, never by time.
    redis.call('HSET',KEYS[11],ARGV[8],ARGV[7])
  else
    redis.call('ZADD',exclusions,now+avoid,ARGV[8])
    redis.call('PEXPIRE',exclusions,math.max(avoid,window,redis.call('PTTL',exclusions)))
  end
end
local function observeLane(first, threshold, state)
  if state=='-1' then return end
  local failures, success, request, exclusions, account = KEYS[first],KEYS[first+1],KEYS[first+2],KEYS[first+3],KEYS[first+4]
  if state=='2' then
    redis.call('ZREMRANGEBYSCORE',exclusions,'-inf',now)
    rotateOrAvoid(exclusions)
    return
  end
  redis.call('ZREMRANGEBYSCORE',failures,'-inf',cutoff)
  local succeeded=tonumber(redis.call('GET',success) or '0')
  local accepted=0
  if state=='1' then
    local previous=redis.call('GET',request)
    if previous=='ok' or previous=='bad' then return end
    redis.call('SET',request,'bad','PX',window)
    accepted=1
    if timedout==1 or (started>succeeded and started>cutoff) then
      redis.call('ZADD',failures,'NX',timedout==1 and now or started,ARGV[7])
    end
  else
    redis.call('SET',request,'ok','PX',window)
    if started>succeeded then
      succeeded=started
      redis.call('SET',success,started,'PX',window)
    end
    redis.call('ZREMRANGEBYSCORE',failures,'-inf',succeeded)
  end
  redis.call('PEXPIRE',failures,window)
  redis.call('ZREMRANGEBYSCORE',exclusions,'-inf',now)
  local count=redis.call('ZCARD',failures)
  if accepted==1 and tonumber(ARGV[13])>0 then
    redis.call('ZREMRANGEBYSCORE',account,'-inf',cutoff)
    -- Requests/retries from one user cannot quarantine an account for everyone.
    -- Renew that user's rolling evidence without moving its timestamp backward.
    local previous=tonumber(redis.call('ZSCORE',account,ARGV[13]) or '0')
    if now>previous then redis.call('ZADD',account,now,ARGV[13]) end
    redis.call('PEXPIRE',account,window)
  end
  -- One attributable account failure must release this user from its sticky
  -- account immediately. Slow-success avoidance keeps its configured threshold;
  -- account-wide quarantine is evaluated separately by the service.
  if (first==1 and failed==1) or
    (first==1 and timedout==1) or
    (first~=1 and threshold>0 and count>=threshold) then
    rotateOrAvoid(exclusions)
  end
  -- One account's short avoidance must not expire another account's longer one.
  redis.call('PEXPIRE',exclusions,math.max(avoid,window,redis.call('PTTL',exclusions)))
  redis.call('ZREMRANGEBYRANK',failures,0,-10001)
end
local sessionFailureState=ARGV[6]
if avoidsession==1 and failed==0 then sessionFailureState='2' end
observeLane(1,tonumber(ARGV[5]),sessionFailureState)
observeLane(6,tonumber(ARGV[9]),ARGV[10])
return 1
`)

func (c *gatewayCache) ObserveProviderRequestHealth(ctx context.Context, e service.ProviderRequestHealthEvent) error {
	base := providerHealthAccountKey(e.AccountID, e.Generation)
	scope := base + ":session:" + e.Session
	member, _ := json.Marshal(service.ProviderSessionAvoidance{AccountID: e.AccountID, Generation: e.Generation})
	failed := 0
	degraded := -1
	if e.Failed || e.TimedOut {
		failed = 1
	} else if e.AvoidSession {
		degraded = -1
	} else if e.Policy.DegradedThreshold > 0 || e.Policy.AccountDegradedThreshold > 0 {
		degraded = 0
		if e.Degraded {
			degraded = 1
		}
	}
	return observeProviderHealthScript.Run(ctx, c.rdb, []string{
		scope + ":failures", scope + ":success", scope + ":request:" + providerHealthDigest(e.RequestID), providerHealthAvoidKey(e.Session), base + ":failed-users",
		scope + ":degraded", scope + ":fast-success", scope + ":slow-request:" + providerHealthDigest(e.RequestID), providerHealthDegradedAvoidKey(e.Session), base + ":degraded-users",
		providerUserRotationKey(e.Session),
	}, e.CompletedAt.UnixMilli(), e.StartedAt.UnixMilli(), e.Policy.WindowSeconds*1000, e.AvoidSeconds*1000, e.Policy.FailureThreshold, failed, e.RequestID, string(member), e.Policy.DegradedThreshold, degraded, boolInt(e.TimedOut), boolInt(e.AvoidSession), strconv.FormatInt(e.UserID, 10), boolInt(e.Policy.Enabled)).Err()
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func (c *gatewayCache) ProviderRecentFailures(ctx context.Context, id int64, generation string, now time.Time, windowSeconds int) (int, error) {
	count, err := c.rdb.ZCount(ctx, providerHealthAccountKey(id, generation)+":failed-users", "("+strconv.FormatInt(now.Add(-time.Duration(windowSeconds)*time.Second).UnixMilli(), 10), "+inf").Result()
	return int(count), err
}
func (c *gatewayCache) ProviderRecentDegradations(ctx context.Context, id int64, generation string, now time.Time, windowSeconds int) (int, error) {
	count, err := c.rdb.ZCount(ctx, providerHealthAccountKey(id, generation)+":degraded-users", "("+strconv.FormatInt(now.Add(-time.Duration(windowSeconds)*time.Second).UnixMilli(), 10), "+inf").Result()
	return int(count), err
}
func (c *gatewayCache) ProviderSessionAvoidances(ctx context.Context, session string, now time.Time) ([]service.ProviderSessionAvoidance, error) {
	pipe := c.rdb.Pipeline()
	rangeBy := &redis.ZRangeBy{Min: "(" + strconv.FormatInt(now.UnixMilli(), 10), Max: "+inf", Count: 100}
	failures := pipe.ZRangeByScoreWithScores(ctx, providerHealthAvoidKey(session), rangeBy)
	degraded := pipe.ZRangeByScoreWithScores(ctx, providerHealthDegradedAvoidKey(session), rangeBy)
	pending := pipe.HGetAll(ctx, providerUserRotationKey(session))
	_, err := pipe.Exec(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]service.ProviderSessionAvoidance, 0, len(failures.Val())+len(degraded.Val()))
	seen := make(map[service.ProviderSessionAvoidance]int)
	for _, v := range append(failures.Val(), degraded.Val()...) {
		member, ok := v.Member.(string)
		if !ok {
			continue
		}
		var a service.ProviderSessionAvoidance
		if json.Unmarshal([]byte(member), &a) != nil || a.AccountID <= 0 {
			continue
		}
		expires := time.UnixMilli(int64(v.Score))
		if i, exists := seen[a]; exists {
			if expires.After(out[i].ExpiresAt) {
				out[i].ExpiresAt = expires
			}
			continue
		}
		seen[a] = len(out)
		a.ExpiresAt = expires
		out = append(out, a)
	}
	for member, token := range pending.Val() {
		var item service.ProviderSessionAvoidance
		if json.Unmarshal([]byte(member), &item) != nil || item.AccountID <= 0 || token == "" {
			continue
		}
		if i, ok := seen[item]; ok {
			out[i].Token, out[i].ExpiresAt = token, time.Time{}
		} else {
			item.Token = token
			out = append(out, item)
		}
	}
	return out, nil
}

var resolveProviderUserRotationsScript = redis.NewScript(`
for i=1,#ARGV,2 do
  if redis.call('HGET',KEYS[1],ARGV[i])==ARGV[i+1] then
    redis.call('HDEL',KEYS[1],ARGV[i])
  end
end
return 1
`)

func (c *gatewayCache) ResolveProviderUserRotations(ctx context.Context, user string, items []service.ProviderSessionAvoidance) error {
	args := make([]any, 0, len(items)*2)
	for _, item := range items {
		if item.Token == "" {
			continue
		}
		member, _ := json.Marshal(service.ProviderSessionAvoidance{AccountID: item.AccountID, Generation: item.Generation})
		args = append(args, string(member), item.Token)
	}
	if len(args) == 0 {
		return nil
	}
	return resolveProviderUserRotationsScript.Run(ctx, c.rdb, []string{providerUserRotationKey(user)}, args...).Err()
}

var _ service.ProviderRequestHealthCache = (*gatewayCache)(nil)
