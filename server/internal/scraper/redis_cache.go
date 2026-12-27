package scraper

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

type RedisETagCache struct{ Client redis.Cmdable }

func (c RedisETagCache) Get(ctx context.Context, key string) (CachedGitHubResponse, bool, error) {
	raw, err := c.Client.Get(ctx, "fh:"+key).Bytes()
	if errors.Is(err, redis.Nil) {
		return CachedGitHubResponse{}, false, nil
	}
	if err != nil {
		return CachedGitHubResponse{}, false, err
	}
	var entry CachedGitHubResponse
	err = json.Unmarshal(raw, &entry)
	return entry, err == nil, err
}

func (c RedisETagCache) Set(ctx context.Context, key string, response CachedGitHubResponse) error {
	raw, err := json.Marshal(response)
	if err != nil {
		return err
	}
	return c.Client.Set(ctx, "fh:"+key, raw, 14*24*time.Hour).Err()
}
