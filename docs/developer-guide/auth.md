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

The Lua globals are `Auth` and `Session`:

```lua
local ok = Auth.login("alice@example.com", "password")
local user = Auth.user()          -- { id, email, roles }

if not Auth.check() then
    return Response:status(401):json({ error = "Unauthorized" })
end

Session:set("theme", "dark")
local theme = Session:get("theme", "light")

Auth.logout()
```

`Auth.attempt(email, password)` is the active-account variant and expects an `active` column. `Auth.register(name, email, password)` hashes with bcrypt and assigns the `user` role when the roles tables exist. See the [Authentication module](../modules/auth.md) for the full API.
