# Metrics

Turbine exposes HTTP, runtime, database, cache, Lua pool, and route metrics.

## Configuration

```yaml
metrics:
  enabled: true
  path: /_metrics
  token: ""
  allow_unauthenticated: false
```

When `token` is set, requests must send `Authorization: Bearer <token>`. In production, the app refuses to mount an unauthenticated metrics endpoint unless `allow_unauthenticated` is explicitly true.

```sh
METRICS_TOKEN=secret
turbine serve
```

## Endpoint formats

| Request | Response |
|---|---|
| `GET /_metrics` | Prometheus text format (`text/plain; version=0.0.4`). |
| `GET /_metrics?format=json` | JSON snapshot. |
| `GET /_metrics?format=html` | HTML dashboard (auto-refreshes). |

The HTML dashboard includes:

- app name, version, environment, Go version, uptime;
- goroutines, CPU count, heap and stack usage, GC cycles and pauses;
- HTTP request totals, in-flight requests, 4xx/5xx counts, average duration;
- database pool state (open, in-use, idle, wait counts);
- cache hits, misses, hit percentage, size, evictions;
- Lua pool size and idle states;
- per-route request counts and average durations.

## Prometheus scrape

```yaml
scrape_configs:
  - job_name: turbine
    authorization:
      credentials: secret
    static_configs:
      - targets: ["myapp:8080"]
    metrics_path: /_metrics
```

## Go API

```go
registry := metrics.NewRegistry()
registry.SetStartupInfo("build_version", "v0.1.2")

server.Use(metrics.NewMiddleware(registry).Handler)

handler := metrics.Handler(registry, nil)
if token != "" {
    handler = metrics.RequireToken(token, handler)
}
```

The registry supports counters, gauges, and histograms:

```go
counter := registry.Counter("jobs_processed_total", "Jobs processed", "type")
counter.With("email").Inc()

gauge := registry.Gauge("queue_depth", "Queue depth", "queue")
gauge.With("emails").Set(12)
```

## Operational notes

- Metrics are process-local. Scrape every replica.
- The HTML dashboard is useful for local debugging; use Prometheus/Grafana for production.
- Protect the endpoint with a token and network policy.
- Route labels can grow if paths contain unbounded user input; prefer parameterized route patterns.
- The metrics middleware records the matched route pattern, not the raw path, for Lua routes.

## Related pages

- [Configuration](config.md)
- [Logging](logging.md)
- [Architecture](../architecture.md)
