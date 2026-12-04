package cache

import (
	"context"
	"encoding/json"
	"time"

	"github.com/redis/go-redis/v9"
)

type RedisCache struct {
	client redis.UniversalClient
	prefix string
	ctx    context.Context
}

func NewRedis(client redis.UniversalClient) *RedisCache {
	return &RedisCache{
		client: client,
		ctx:    context.Background(),
	}
}

func NewRedisFromURL(url string) (*RedisCache, error) {
	opts, err := redis.ParseURL(url)
	if err != nil {
		return nil, err
	}
	return NewRedis(redis.NewClient(opts)), nil
}

func (c *RedisCache) WithPrefix(prefix string) *RedisCache {
	c.prefix = prefix
	return c
}

func (c *RedisCache) prefixed(key string) string {
	if c.prefix == "" {
		return key
	}
	return c.prefix + key
}

func (c *RedisCache) Get(key string) (any, bool) {
	data, err := c.client.Get(c.ctx, c.prefixed(key)).Bytes()
	if err != nil {
		return nil, false
	}
	var val any
	if err := json.Unmarshal(data, &val); err != nil {
		return nil, false
	}
	return val, true
}

func (c *RedisCache) Set(key string, value any, ttl time.Duration) {
	data, err := json.Marshal(value)
	if err != nil {
		return
	}
	c.client.Set(c.ctx, c.prefixed(key), data, ttl)
}

func (c *RedisCache) Delete(key string) {
	c.client.Del(c.ctx, c.prefixed(key))
}

func (c *RedisCache) Clear() {
	if c.prefix == "" {
		c.client.FlushDB(c.ctx)
		return
	}
	iter := c.client.Scan(c.ctx, 0, c.prefix+"*", 0).Iterator()
	for iter.Next(c.ctx) {
		c.client.Del(c.ctx, iter.Val())
	}
}

func (c *RedisCache) Has(key string) bool {
	n, err := c.client.Exists(c.ctx, c.prefixed(key)).Result()
	return err == nil && n > 0
}

func (c *RedisCache) GetOrSet(key string, fn func() (any, error), ttl time.Duration) (any, error) {
	if val, ok := c.Get(key); ok {
		return val, nil
	}
	val, err := fn()
	if err != nil {
		return nil, err
	}
	c.Set(key, val, ttl)
	return val, nil
}
