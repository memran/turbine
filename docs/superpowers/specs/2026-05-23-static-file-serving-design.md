# Static File Serving from `public/`

## Summary

Auto-serve static files from the `public/` directory with cache headers and SPA fallback. If the directory exists at startup, it is mounted at `/` via a custom handler that wraps `http.FileServer`.

## Design

### Activation

Automatic: in `App.Start()`, check `os.Stat("public")`. If it is a directory, register the static handler at `/`. No CLI flags, no config options.

### Registration Order

In `App.Start()`, routes are registered in this order:

1. Middleware (Recovery, Logger, CORS)
2. **Auto-wire `public/` static files** (new)
3. pprof debug endpoints
4. Benchmark `/bench/go`
5. Lua auto-routes from `scripts/routes/`
6. `scripts/routes.lua` (user-defined Lua routes)

Dynamic Lua routes registered later override static file paths (chi matches the last-registered handler for a given pattern).

### Cache Headers

A custom handler wraps `http.FileServer` and sets `Cache-Control` before delegating. The header value depends on the file extension and whether the filename contains a content hash:

| File type | Pattern | Cache-Control |
|-----------|---------|---------------|
| Hashed assets | `\.[a-f0-9]{8,}\.\w+$` (e.g. `app.a1b2c3d4.js`) | `public, max-age=31536000, immutable` |
| Static assets | `.css`, `.js`, `.mjs`, `.woff2`, `.woff`, `.ttf`, `.eot`, `.png`, `.jpg`, `.jpeg`, `.gif`, `.svg`, `.ico`, `.webp`, `.avif`, `.mp4`, `.webm` | `public, max-age=86400` |
| Everything else | `.html`, `.json`, `.xml`, `.txt`, etc. | `no-cache` |

### SPA Fallback

For GET requests where the requested file does not exist in `public/`, serve `public/index.html` instead. Implementation:

- Wrap `http.ResponseWriter` to capture the status code
- Call inner `http.FileServer` to attempt serving the requested file
- If the response status is 404 and the request method is GET:
  - Read `public/index.html` and write it as the response (status 200, Content-Type: text/html)
  - If `public/index.html` does not exist, pass through the original 404

### Bug Fix: Duplicate Registration in `Server.Static()`

`Server.Static()` currently double-registers: `s.router.Handle()` plus `s.routeList.Static()`. Fix: remove the direct `s.router.Handle()` call.

### Files Changed

| File | Change |
|------|--------|
| `turbine/http/static.go` | **New file** — `StaticHandler(root string) http.Handler` with cache headers + SPA fallback |
| `turbine/http/server.go:111-115` | Fix duplicate, use `StaticHandler` |
| `turbine/http/router.go:97-107` | `Router.Static()` uses `StaticHandler` |
| `turbine/app.go` | Auto-wire `public/` in `Start()` |

### New Types / Functions (in `static.go`)

```go
// StaticHandler returns a handler that serves files from root with:
// - Cache-Control headers based on file extension and hash detection
// - SPA fallback (serve index.html on 404 for GET requests)
func StaticHandler(root string) http.Handler

// cacheHeaderForPath returns the appropriate Cache-Control header value.
func cacheHeaderForPath(path string) string

// hasHashInName returns true if the filename contains a content hash segment.
// Detects patterns like app.a1b2c3d4.js (8+ hex chars between dots).
func hasHashInName(filename string) bool
```

### Non-goals

- No directory listing
- No config options or CLI flags
- No gzip/brotli compression (chi's compress middleware is separate)
