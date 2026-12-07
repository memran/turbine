# Middleware (Go)

Go middleware wraps `http.Handler` with `func(http.Handler) http.Handler` signature via the chi router.

## Built-in Middleware

### Recovery
Catches panics and returns 500 with stack trace.

```go
server.Use(http.Recovery(logger))
```

### Logger
Logs method, path, status, duration, remote address.

```go
server.Use(http.Logger(logger, true))
```

### CORS
Configures cross-origin headers.

```go
corsCfg := &http.CORSCfg{
    Origins:     []string{"https://app.example.com"},
    Methods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
    Headers:     []string{"Content-Type", "Authorization"},
    Credentials: true,
    MaxAgeSec:   86400,
}
server.Use(http.CORS(corsCfg))
```

### BasicAuth
Simple username/password authentication.

```go
server.Use(http.BasicAuth("admin", "password"))
```

### RateLimit
IP-based rate limiting (in-memory, not persistent).

```go
server.Use(http.RateLimit(100, time.Minute)) // 100 requests per minute
```

### ContentType
Requires `Content-Type` header on POST/PUT/PATCH requests.

```go
server.Use(http.ContentType)
```

### RequestSize
Limits request body size.

```go
server.Use(http.RequestSize(10 << 20)) // 10MB
```

### SecurityHeaders
Sets recommended security headers.

```go
server.Use(http.SecurityHeaders)
// X-Content-Type-Options: nosniff
// X-Frame-Options: DENY
// X-XSS-Protection: 1; mode=block
// Referrer-Policy: strict-origin-when-cross-origin
```

## Custom Middleware

```go
func CustomHeader(name, value string) func(http.Handler) http.Handler {
    return func(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            w.Header().Set(name, value)
            next.ServeHTTP(w, r)
        })
    }
}

server.Use(CustomHeader("X-Powered-By", "Turbine"))
```
