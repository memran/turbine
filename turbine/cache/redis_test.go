package cache

import (
	"os"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

var (
	redisOnce   sync.Once
	redisClient *RedisCache
	redisErr    error
)

func testRedis() (*RedisCache, error) {
	redisOnce.Do(func() {
		u := os.Getenv("REDIS_URL")
		if u == "" {
			u = "redis://localhost:6379/0"
		}
		opts, err := redis.ParseURL(u)
		if err != nil {
			redisErr = err
			return
		}
		opts.DialTimeout = 200 * time.Millisecond
		opts.ReadTimeout = 500 * time.Millisecond
		opts.MaxRetries = 1
		redisClient = NewRedis(redis.NewClient(opts))
		redisErr = redisClient.client.Ping(redisClient.ctx).Err()
	})
	if redisErr != nil {
		return nil, redisErr
	}
	redisClient.Clear()
	return redisClient, nil
}

func skipIfNoRedis(t *testing.T) *RedisCache {
	t.Helper()
	rc, err := testRedis()
	if err != nil {
		t.Skipf("redis not available: %v", err)
	}
	return rc
}

func TestRedisGetSet(t *testing.T) {
	rc := skipIfNoRedis(t)
	rc.Set("key1", "val1", time.Minute)
	v, ok := rc.Get("key1")
	if !ok || v != "val1" {
		t.Fatalf("expected val1, got %v (ok=%v)", v, ok)
	}
	_, ok = rc.Get("nonexistent")
	if ok {
		t.Fatal("expected miss for nonexistent key")
	}
}

func TestRedisGetSetWithTypes(t *testing.T) {
	rc := skipIfNoRedis(t)
	rc.Set("int", 42, time.Minute)
	v, ok := rc.Get("int")
	if !ok {
		t.Fatal("expected hit")
	}
	f, ok2 := v.(float64)
	if !ok2 {
		t.Fatalf("expected float64 from JSON deserialization, got %T", v)
	}
	if f != 42 {
		t.Fatalf("expected 42, got %v", f)
	}
	rc.Set("bool", true, time.Minute)
	v, ok = rc.Get("bool")
	if !ok || v != true {
		t.Fatalf("expected true, got %v", v)
	}
}

func TestRedisGetSetWithPrefix(t *testing.T) {
	rc := skipIfNoRedis(t)
	rc.WithPrefix("test:")
	rc.Set("k", "v", time.Minute)
	v, ok := rc.Get("k")
	if !ok || v != "v" {
		t.Fatalf("expected v, got %v", v)
	}
}

func TestRedisExpiry(t *testing.T) {
	rc := skipIfNoRedis(t)
	rc.Set("ek", "ev", 50*time.Millisecond)
	time.Sleep(100 * time.Millisecond)
	_, ok := rc.Get("ek")
	if ok {
		t.Fatal("expected miss after expiry")
	}
}

func TestRedisDelete(t *testing.T) {
	rc := skipIfNoRedis(t)
	rc.Set("dk", "dv", time.Minute)
	rc.Delete("dk")
	_, ok := rc.Get("dk")
	if ok {
		t.Fatal("expected miss after delete")
	}
}

func TestRedisHas(t *testing.T) {
	rc := skipIfNoRedis(t)
	rc.Set("hk", "hv", time.Minute)
	if !rc.Has("hk") {
		t.Fatal("expected Has true")
	}
	if rc.Has("missing") {
		t.Fatal("expected Has false")
	}
}

func TestRedisClear(t *testing.T) {
	rc := skipIfNoRedis(t)
	rc.WithPrefix("clear:")
	rc.Set("a", 1, time.Minute)
	rc.Set("b", 2, time.Minute)
	rc.Clear()
	if rc.Has("a") || rc.Has("b") {
		t.Fatal("expected empty after Clear")
	}
}

func TestRedisClearAll(t *testing.T) {
	rc := skipIfNoRedis(t)
	rc.Set("ga", 1, time.Minute)
	rc.Clear()
	_, ok := rc.Get("ga")
	if ok {
		t.Fatal("expected FlushDB to clear all")
	}
}

func TestRedisGetOrSet(t *testing.T) {
	rc := skipIfNoRedis(t)
	callCount := 0
	fn := func() (any, error) {
		callCount++
		return "computed", nil
	}
	v, err := rc.GetOrSet("gos", fn, time.Minute)
	if err != nil || v != "computed" {
		t.Fatalf("expected computed, got %v", v)
	}
	if callCount != 1 {
		t.Fatalf("expected fn called once, got %d", callCount)
	}
	v, err = rc.GetOrSet("gos", fn, time.Minute)
	if err != nil || v != "computed" {
		t.Fatalf("expected cached, got %v", v)
	}
	if callCount != 1 {
		t.Fatalf("expected fn not called again, got %d", callCount)
	}
}

func TestNewRedisFromURLInvalid(t *testing.T) {
	_, err := NewRedisFromURL("not-a-url!")
	if err == nil {
		t.Fatal("expected error for invalid URL")
	}
}
