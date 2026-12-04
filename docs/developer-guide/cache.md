# Cache

In-memory cache with TTL support and a noop implementation for testing.

## Interface

```go
type Cache interface {
    Get(key string) (any, bool)
    Set(key string, value any, ttl time.Duration)
    Delete(key string)
    Clear()
    Has(key string) bool
    GetOrSet(key string, fn func() (any, error), ttl time.Duration) (any, error)
}
```

## Memory Cache

```go
cache := cache.NewMemory("turbine:")
cache.Set("users:1", user, 5*time.Minute)

if val, ok := cache.Get("users:1"); ok {
    user := val.(*User)
}

cache.Has("users:1")  // true/false
cache.Delete("users:1")
cache.Clear()

// GetOrSet: atomic get-or-compute
val, err := cache.GetOrSet("stats", func() (any, error) {
    return computeExpensiveStats()
}, 10*time.Minute)
```

## Features

- **Key prefixing**: Automatic prefix to avoid key collisions
- **TTL eviction**: Background goroutine evicts expired entries every 5 minutes
- **GetOrSet**: Atomic pattern for cache warming with compute function

## Resolution

```go
// In Init():
if cfg.Cache.Driver == "memory" || cfg.Cache.Driver == "" {
    a.cache = cache.NewMemory(cfg.Cache.Prefix)
}
```
