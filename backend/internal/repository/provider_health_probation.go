package repository

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"
)

func providerHealthProbationKey(id int64) string {
	return fmt.Sprintf("provider_health:v1:probation:%d", id)
}

func (c *gatewayCache) SetProviderHealthProbation(ctx context.Context, id int64, token string) error {
	return c.rdb.Set(ctx, providerHealthProbationKey(id), token, 0).Err()
}

var clearProviderHealthProbation = redis.NewScript(`
if redis.call('GET',KEYS[1]) == ARGV[1] then return redis.call('DEL',KEYS[1]) end
return 0`)

func (c *gatewayCache) ClearProviderHealthProbation(ctx context.Context, id int64, token string) error {
	return clearProviderHealthProbation.Run(ctx, c.rdb, []string{providerHealthProbationKey(id)}, token).Err()
}

func (c *concurrencyCache) ProviderHealthProbationActive(ctx context.Context, id int64) (bool, error) {
	n, err := c.rdb.Exists(ctx, providerHealthProbationKey(id)).Result()
	return n > 0, err
}
