# Cache

Turbine exposes a small cache API to Lua and a `cache.Cache` interface to Go. The default driver is an in-memory LRU cache; Redis is supported for shared caching.

## Lua API

```lua
Cache.set("user:1", user, 300)       -- 300 seconds
local user = Cache.get("user:1")

Cache.has("user:1")
Cache.delete("user:1")
Cache.clear()
```

| Method | Returns | Description |
|---|---|---|
| `Cache.get(key)` | any or nil | Read a value. |
| `Cache.set(key, value, ttlSeconds)` | — | Write with an optional TTL. `0`/omitted means no expiry. |
| `Cache.has(key)` | boolean | Whether a non-expired key exists. |
| `Cache.delete(key)` | — | Remove a key. |
| `Cache.clear()` | — | Remove every key. |
| `Cache.remember(key, ttlSeconds, fn)` | any | Return the cached value or call `fn` and cache its result. |
| `Cache.remember_forever(key, fn)` | any | Same as `remember` with no expiry. |
| `Cache.pull(key)` | any or nil | Read and delete a key. |
| `Cache.add(key, value, ttlSeconds)` | boolean | Set only if the key does not exist. |

`ttlSeconds` is a number of seconds. Values are converted through the same Lua/Go bridge as JSON data; tables become maps or arrays.

## Examples

### Cache an expensive read

```lua
local stats = Cache.remember("dashboard:stats", 60, function()
    return db.raw([[
        SELECT COUNT(*) AS users,
               (SELECT COUNT(*) FROM posts) AS posts
        FROM users
    ]])[1]
end)
```

### One-time token

```lua
local token = Crypto.random_hex(24)
Cache.set("reset:" .. token, user.id, 900)

local userID = Cache.pull("reset:" .. token)
if not userID then
    return Response:status(400):json({ error = "Invalid or expired token" })
end
```

### Prevent duplicate work

```lua
if not Cache.add("job:report:" .. date, true, 3600) then
    return Response:json({ status = "already scheduled" })
end
```

## Drivers

The memory driver is the default. Redis is enabled through environment configuration:

```sh
CACHE_DRIVER=redis
REDIS_URL=redis://localhost:6379/0
```

The cache prefix is configurable in Go:

```go
app.WithCache(cache.NewMemory("myapp:"))
```

## Go API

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

### Memory cache

```go
c := cache.NewMemory("app:")
defer c.Close()

c.Set("users:1", user, 5*time.Minute)

if value, ok := c.Get("users:1"); ok {
    user = value.(*User)
}

value, err := c.GetOrSet("stats", func() (any, error) {
    return computeStats()
}, 10*time.Minute)
```

The memory cache is bounded (10,000 entries by default), evicts expired entries, and exposes `Stats()` with hits, misses, and size.

### Redis cache

```go
rc, err := cache.NewRedisFromURL("redis://localhost:6379/0")
if err != nil {
    log.Fatal(err)
}
rc = rc.WithPrefix("myapp:")
```

Redis values are JSON-encoded.

## Behavior notes

- The memory cache is per process. Multiple app instances do not share it.
- `Cache.remember` computes on a miss; concurrent requests may compute concurrently in the Lua API.
- `Cache.clear()` on Redis with a prefix scans and deletes only that prefix.
- Cache keys are not namespaced by user or tenant automatically; include those in the key.

## Related pages

- [Cache deep dive](../developer-guide/cache.md)
- [Configuration](config.md)
