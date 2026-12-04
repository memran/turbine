package http

import (
	"crypto/subtle"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/memran/go-consolekit/console"
)

func Recovery(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ww := NewResponseWriter(w)
			defer func() {
				if rec := recover(); rec != nil {
					stack := string(debug.Stack())
					if logger != nil {
						logger.Error("panic recovered",
							"error", rec,
							"path", r.URL.Path,
							"method", r.Method,
							"stack", stack,
						)
					}
					if err := WritePanicLog(stack, r); err != nil && logger != nil {
						logger.Error("failed to write panic log", "error", err)
					}

					// Once the handler has written a status/body the response is
					// already on the wire; appending an error document would
					// corrupt it further. Log and stop instead.
					if ww.Written() {
						if logger != nil {
							logger.Warn("panic after response started; leaving partial response intact",
								"path", r.URL.Path, "method", r.Method)
						}
						return
					}

					ww.Header().Set("Content-Type", "application/json")
					ww.WriteHeader(http.StatusInternalServerError)
					ww.Write([]byte(`{"error":"Internal Server Error"}`))
				}
			}()
			next.ServeHTTP(ww, r)
		})
	}
}

func Logger(logger *slog.Logger, enabled bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !enabled {
				next.ServeHTTP(w, r)
				return
			}
			start := time.Now()
			ww := NewResponseWriter(w)
			next.ServeHTTP(ww, r)
			logger.Info("request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", ww.Status(),
				"duration", time.Since(start).String(),
				"remote", r.RemoteAddr,
			)
		})
	}
}

func CORS(cfg interface {
	AllowedOrigins() []string
	AllowedMethods() []string
	AllowedHeaders() []string
	AllowCredentials() bool
	MaxAge() int
}) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			allowed, wildcard := originAllowed(cfg.AllowedOrigins(), origin)

			if origin != "" {
				w.Header().Add("Vary", "Origin")
			}

			if allowed {
				// A wildcard must never be combined with credentials: reflect the
				// concrete origin instead, or browsers reject the response.
				if wildcard && !cfg.AllowCredentials() {
					w.Header().Set("Access-Control-Allow-Origin", "*")
				} else {
					w.Header().Set("Access-Control-Allow-Origin", origin)
				}
				w.Header().Set("Access-Control-Allow-Methods", join(cfg.AllowedMethods()))
				w.Header().Set("Access-Control-Allow-Headers", join(cfg.AllowedHeaders()))
				w.Header().Set("Access-Control-Max-Age", strconv.Itoa(cfg.MaxAge()))
				if cfg.AllowCredentials() {
					w.Header().Set("Access-Control-Allow-Credentials", "true")
				}
			}

			if r.Method == "OPTIONS" {
				// A preflight from a disallowed origin gets no CORS headers, so the
				// browser blocks the actual request.
				w.WriteHeader(http.StatusNoContent)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// originAllowed reports whether origin is permitted. wildcard is true when the
// allowlist contains "*".
func originAllowed(allowed []string, origin string) (ok bool, wildcard bool) {
	if origin == "" {
		return false, false
	}
	origin = strings.TrimRight(origin, "/")
	for _, a := range allowed {
		if a == "*" {
			return true, true
		}
		if strings.EqualFold(strings.TrimRight(a, "/"), origin) {
			return true, false
		}
	}
	return false, false
}

func BasicAuth(username, password string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u, p, ok := r.BasicAuth()
			if !ok || !constantTimeEqual(u, username) || !constantTimeEqual(p, password) {
				w.Header().Set("WWW-Authenticate", `Basic realm="restricted"`)
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func constantTimeEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func RateLimit(requests int, duration time.Duration) func(http.Handler) http.Handler {
	type visitor struct {
		count    int
		lastSeen time.Time
	}

	var mu sync.Mutex
	visitors := make(map[string]*visitor)
	lastSweep := time.Now()

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := r.RemoteAddr
			now := time.Now()

			mu.Lock()
			// Opportunistically evict idle visitors so the map stays bounded.
			if now.Sub(lastSweep) >= duration {
				for k, v := range visitors {
					if now.Sub(v.lastSeen) >= duration {
						delete(visitors, k)
					}
				}
				lastSweep = now
			}

			v, exists := visitors[ip]
			if !exists {
				visitors[ip] = &visitor{count: 1, lastSeen: now}
				mu.Unlock()
				next.ServeHTTP(w, r)
				return
			}

			if now.Sub(v.lastSeen) > duration {
				v.count = 1
				v.lastSeen = now
				mu.Unlock()
				next.ServeHTTP(w, r)
				return
			}

			v.count++
			v.lastSeen = now
			limited := v.count > requests
			mu.Unlock()

			if limited {
				http.Error(w, "Too Many Requests", http.StatusTooManyRequests)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func ContentType(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" || r.Method == "PUT" || r.Method == "PATCH" {
			if ct := r.Header.Get("Content-Type"); ct == "" {
				http.Error(w, "Content-Type header required", http.StatusBadRequest)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func RequestSize(maxBytes int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
			next.ServeHTTP(w, r)
		})
	}
}

func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-XSS-Protection", "1; mode=block")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}

func ContentSecurityPolicy(policy string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Security-Policy", policy)
			next.ServeHTTP(w, r)
		})
	}
}

func DefaultCSP() func(http.Handler) http.Handler {
	return ContentSecurityPolicy("default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; connect-src 'self'")
}

func HSTS(maxAgeSeconds int, includeSubdomains, preload bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.TLS != nil {
				v := "max-age=" + strconv.Itoa(maxAgeSeconds)
				if includeSubdomains {
					v += "; includeSubDomains"
				}
				if preload {
					v += "; preload"
				}
				w.Header().Set("Strict-Transport-Security", v)
			}
			next.ServeHTTP(w, r)
		})
	}
}

func PermissionsPolicy(policy string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Permissions-Policy", policy)
			next.ServeHTTP(w, r)
		})
	}
}

func DefaultPermissionsPolicy() func(http.Handler) http.Handler {
	return PermissionsPolicy("camera=(), microphone=(), geolocation=(), interest-cohort=()")
}

func CrossOriginPolicy(isolate bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isolate {
				w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
				w.Header().Set("Cross-Origin-Embedder-Policy", "require-corp")
			}
			w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
			next.ServeHTTP(w, r)
		})
	}
}

func CacheControl(maxAgeSeconds int, immutable bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			v := "public, max-age=" + strconv.Itoa(maxAgeSeconds)
			if immutable {
				v += ", immutable"
			}
			w.Header().Set("Cache-Control", v)
			next.ServeHTTP(w, r)
		})
	}
}

func RemoveServerHeader(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "")
		next.ServeHTTP(w, r)
	})
}

func SecureHeaders(enableHSTS bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("X-Frame-Options", "DENY")
			w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
			w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'")
			w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
			w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
			if enableHSTS && r.TLS != nil {
				w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
			}
			next.ServeHTTP(w, r)
		})
	}
}

type CORSCfg struct {
	Origins     []string
	Methods     []string
	Headers     []string
	Credentials bool
	MaxAgeSec   int
}

func (c *CORSCfg) AllowedOrigins() []string { return c.Origins }
func (c *CORSCfg) AllowedMethods() []string { return c.Methods }
func (c *CORSCfg) AllowedHeaders() []string { return c.Headers }
func (c *CORSCfg) AllowCredentials() bool   { return c.Credentials }
func (c *CORSCfg) MaxAge() int              { return c.MaxAgeSec }

func join(s []string) string {
	return console.CollectFrom(s).Implode(", ")
}
