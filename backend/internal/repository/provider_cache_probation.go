package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

var providerCacheProbationScript = redis.NewScript(`
local now, max_sessions = tonumber(ARGV[1]), tonumber(ARGV[3])
redis.call('ZREMRANGEBYSCORE',KEYS[1],'-inf',now-120000)
if redis.call('ZSCORE',KEYS[1],ARGV[2]) or redis.call('ZCARD',KEYS[1]) < max_sessions then
 redis.call('ZADD',KEYS[1],now,ARGV[2])
 redis.call('PEXPIRE',KEYS[1],180000)
 return 1
end
return 0
`)

func (c *gatewayCache) AdmitProviderCacheProbation(ctx context.Context, accountID int64, generation, session string, maxSessions int, now time.Time) (bool, error) {
	key := fmt.Sprintf("provider_cache:probation:%d:%s", accountID, providerHealthDigest(generation))
	v, err := providerCacheProbationScript.Run(ctx, c.rdb, []string{key}, now.UnixMilli(), providerHealthDigest(session), maxSessions).Int()
	return v == 1, err
}
