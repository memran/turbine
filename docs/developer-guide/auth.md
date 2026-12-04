# Auth

JWT-based authentication with session management.

## Manager

```go
store := auth.NewMemorySessionStore()
mgr := auth.New("my-secret-key", 24*time.Hour, store)

// Optional: issue and require iss/aud claims.
mgr.SetTokenIdentity("my-app", "my-api")
```

## Token Operations

```go
// Generate
token, err := mgr.GenerateToken("user-1", "alice@example.com", []string{"admin"})

// Validate
claims, err := mgr.ValidateToken(token)
claims.UserID  // "user-1"
claims.Email   // "alice@example.com"
claims.Roles   // ["admin"]

// Create session
session, token, err := mgr.CreateSession("user-1", "alice@example.com", []string{"user"})

// Get session
session, err := mgr.GetSession(token)

// Revoke
err := mgr.RevokeSession(token)
```

## Claims

```go
type Claims struct {
    jwt.RegisteredClaims
    UserID string   `json:"user_id"`
    Email  string   `json:"email"`
    Roles  []string `json:"roles"`
}
```

`SetTokenIdentity` populates `iss`/`aud` on newly issued tokens and validates them on parse. If either value is empty, that check is disabled for backward compatibility. Tokens issued before enabling an issuer/audience must be reissued.

## Session Storage

```go
// In-memory (development)
store := auth.NewMemorySessionStore()

// Custom (implement SessionRepository)
type SessionRepository interface {
    Get(token string) (*Session, error)
    Set(token string, session *Session, ttl time.Duration) error
    Delete(token string) error
}
```

## Lua Integration

The auth module (planned) exposes these operations to Lua:

```lua
local token = auth.attempt("alice@example.com", "password")
local claims = auth.validate(token)
auth.revoke(token)
```
