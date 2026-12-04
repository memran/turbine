package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/pprof"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/memran/turbine/turbine/lua"
	"github.com/memran/turbine/turbine/template"
)

type Server struct {
	addr         string
	router       *chi.Mux
	logger       *slog.Logger
	server       *http.Server
	middleware   []func(http.Handler) http.Handler
	templates    template.Renderer
	lua          atomic.Pointer[lua.Engine]
	routeList    *Router
	env          string
	bodyLimit    int64
	maxHeader    int
	trustProxy   bool
	readTimeout  time.Duration
	writeTimeout time.Duration
	idleTimeout  time.Duration

	// Lua routes live in their own mux so a hot reload can swap the whole
	// table atomically. chi cannot remove routes once registered.
	luaMu       sync.Mutex
	luaMux      atomic.Pointer[chi.Mux]
	luaRoutes   []luaRouteSpec
	luaPending  []luaRouteSpec
	luaBuilding bool

	staticMu     sync.RWMutex
	staticMounts []staticMount

	dispatchMu         sync.Mutex
	dispatchRegistered bool
}

type luaRouteSpec struct {
	Method     string
	Pattern    string
	Target     string
	Middleware []string
}

type staticMount struct {
	prefix string
	root   string
}

func NewServer(addr string, logger *slog.Logger) *Server {
	chiRouter := chi.NewRouter()

	s := &Server{
		addr:      addr,
		router:    chiRouter,
		logger:    logger,
		routeList: NewRouter(chiRouter),
		// Fail safe: error pages must not leak source details unless the
		// application explicitly opts into development mode.
		env:          "production",
		maxHeader:    1 << 20,
		readTimeout:  30 * time.Second,
		writeTimeout: 30 * time.Second,
		idleTimeout:  120 * time.Second,
	}

	chiRouter.Use(middleware.RequestID)
	chiRouter.Use(s.trustedRealIP)
	chiRouter.Use(trimTrailingSlash)
	chiRouter.NotFound(func(w http.ResponseWriter, r *http.Request) {
		if mux := s.luaMux.Load(); mux != nil {
			mux.ServeHTTP(w, r)
			return
		}
		s.serveStaticOr404(w, r)
	})

	return s
}

// SetTrustProxy enables X-Real-IP / X-Forwarded-For handling. It must only be
// enabled when every request comes through a proxy you control; otherwise
// clients can spoof their source address.
func (s *Server) SetTrustProxy(enabled bool) {
	s.trustProxy = enabled
}

// trustedRealIP replaces chi's RealIP, which trusts proxy headers
// unconditionally. Headers are only honoured when trust is explicitly enabled.
func (s *Server) trustedRealIP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.trustProxy {
			if ip := strings.TrimSpace(r.Header.Get("X-Real-IP")); ip != "" {
				r.RemoteAddr = ip
			} else if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
				// The nearest proxy appends the real client address last;
				// earlier entries are client-controlled.
				parts := strings.Split(xff, ",")
				if ip := strings.TrimSpace(parts[len(parts)-1]); ip != "" {
					r.RemoteAddr = ip
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// SetEnv sets the runtime environment used to decide how much error detail is
// exposed to clients. Only "development" enables stack traces and source.
func (s *Server) SetEnv(env string) {
	s.env = env
}

// SetAddr overrides the listen address (e.g. from a CLI flag).
func (s *Server) SetAddr(addr string) {
	if addr != "" {
		s.addr = addr
	}
}

// SetBodyLimit caps request bodies read by Lua routes. Zero disables the cap.
func (s *Server) SetBodyLimit(n int64) {
	s.bodyLimit = n
}

// SetMaxHeaderBytes overrides the default 1 MiB header limit.
func (s *Server) SetMaxHeaderBytes(n int) {
	if n > 0 {
		s.maxHeader = n
	}
}

// SetTimeouts overrides the HTTP read/write/idle timeouts. Non-positive values
// keep the current setting.
func (s *Server) SetTimeouts(read, write, idle time.Duration) {
	if read > 0 {
		s.readTimeout = read
	}
	if write > 0 {
		s.writeTimeout = write
	}
	if idle > 0 {
		s.idleTimeout = idle
	}
}

func (s *Server) SetTemplateEngine(t template.Renderer) {
	s.templates = t
}

func (s *Server) SetLuaEngine(l *lua.Engine) {
	s.lua.Store(l)
}

func (s *Server) SwapLuaEngine(new *lua.Engine) *lua.Engine {
	return s.lua.Swap(new)
}

func (s *Server) MountDebugPprof() {
	s.router.HandleFunc("/debug/pprof/", pprof.Index)
	s.router.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	s.router.HandleFunc("/debug/pprof/profile", pprof.Profile)
	s.router.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	s.router.HandleFunc("/debug/pprof/trace", pprof.Trace)
	s.router.Handle("/debug/pprof/heap", pprof.Handler("heap"))
	s.router.Handle("/debug/pprof/goroutine", pprof.Handler("goroutine"))
	s.router.Handle("/debug/pprof/threadcreate", pprof.Handler("threadcreate"))
	s.router.Handle("/debug/pprof/block", pprof.Handler("block"))
	s.router.Handle("/debug/pprof/mutex", pprof.Handler("mutex"))
	s.router.Handle("/debug/pprof/allocs", pprof.Handler("allocs"))
}

func (s *Server) Router() *Router {
	return s.routeList
}

// Handler exposes the root HTTP handler (useful for tests and custom servers).
func (s *Server) Handler() http.Handler {
	return s.router
}

func (s *Server) Use(mwf ...func(http.Handler) http.Handler) {
	s.middleware = append(s.middleware, mwf...)
	s.router.Use(mwf...)
}

func (s *Server) Group(fn func(r chi.Router)) chi.Router {
	return s.router.Group(fn)
}

func (s *Server) Get(pattern string, handler http.HandlerFunc) {
	s.router.Get(pattern, s.wrap(handler))
}

func (s *Server) Post(pattern string, handler http.HandlerFunc) {
	s.router.Post(pattern, s.wrap(handler))
}

func (s *Server) Put(pattern string, handler http.HandlerFunc) {
	s.router.Put(pattern, s.wrap(handler))
}

func (s *Server) Patch(pattern string, handler http.HandlerFunc) {
	s.router.Patch(pattern, s.wrap(handler))
}

func (s *Server) Delete(pattern string, handler http.HandlerFunc) {
	s.router.Delete(pattern, s.wrap(handler))
}

func (s *Server) Head(pattern string, handler http.HandlerFunc) {
	s.router.Head(pattern, s.wrap(handler))
}

func (s *Server) Options(pattern string, handler http.HandlerFunc) {
	s.router.Options(pattern, s.wrap(handler))
}

// Static mounts a directory. The catch-all dispatcher tries the current Lua
// route table first, then static files, so reloaded Lua routes always win.
func (s *Server) Static(prefix, root string) {
	if !strings.HasPrefix(prefix, "/") {
		prefix = "/" + prefix
	}
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}

	s.ensureDynamicDispatch()

	s.staticMu.Lock()
	s.staticMounts = append(s.staticMounts, staticMount{prefix: prefix, root: root})
	s.staticMu.Unlock()

	s.routeList.AddStatic(prefix, root)
}

// ensureDynamicDispatch registers a single wildcard route that forwards to the
// current Lua mux or static mounts. A route (rather than chi's NotFound) is
// required so the global middleware chain runs even when the app has no Go
// routes registered.
func (s *Server) ensureDynamicDispatch() {
	s.dispatchMu.Lock()
	defer s.dispatchMu.Unlock()
	if s.dispatchRegistered {
		return
	}
	s.router.Handle("/*", http.HandlerFunc(s.dispatchDynamic))
	s.dispatchRegistered = true
}

func (s *Server) dispatchDynamic(w http.ResponseWriter, r *http.Request) {
	if mux := s.luaMux.Load(); mux != nil {
		mux.ServeHTTP(w, r)
		return
	}
	s.serveStaticOr404(w, r)
}

func (s *Server) serveStaticOr404(w http.ResponseWriter, r *http.Request) {
	s.staticMu.RLock()
	mounts := append([]staticMount(nil), s.staticMounts...)
	s.staticMu.RUnlock()

	var match *staticMount
	for i := range mounts {
		if strings.HasPrefix(r.URL.Path, mounts[i].prefix) {
			if match == nil || len(mounts[i].prefix) > len(match.prefix) {
				match = &mounts[i]
			}
		}
	}
	if match == nil {
		http.NotFound(w, r)
		return
	}

	fs := http.FileServer(http.Dir(match.root))
	http.StripPrefix(match.prefix, fs).ServeHTTP(w, r)
}

func (s *Server) LuaRoute(method, pattern, target string, middleware ...string) {
	s.ensureDynamicDispatch()

	spec := luaRouteSpec{
		Method:     strings.ToUpper(method),
		Pattern:    pattern,
		Target:     target,
		Middleware: append([]string(nil), middleware...),
	}

	s.luaMu.Lock()
	defer s.luaMu.Unlock()

	if s.luaBuilding {
		s.luaPending = append(s.luaPending, spec)
		return
	}
	s.luaRoutes = append(s.luaRoutes, spec)
	s.rebuildLuaMuxLocked()
}

// BeginLuaRouteUpdate starts collecting a replacement Lua route table. The
// existing table keeps serving requests until CommitLuaRouteUpdate; an error
// during route loading can call AbortLuaRouteUpdate to discard the pending set.
func (s *Server) BeginLuaRouteUpdate() {
	s.luaMu.Lock()
	defer s.luaMu.Unlock()
	s.luaBuilding = true
	s.luaPending = nil
}

func (s *Server) CommitLuaRouteUpdate() {
	s.luaMu.Lock()
	defer s.luaMu.Unlock()
	if !s.luaBuilding {
		return
	}
	s.luaRoutes = s.luaPending
	s.luaPending = nil
	s.luaBuilding = false
	s.rebuildLuaMuxLocked()
}

func (s *Server) AbortLuaRouteUpdate() {
	s.luaMu.Lock()
	defer s.luaMu.Unlock()
	if !s.luaBuilding {
		return
	}
	s.luaPending = nil
	s.luaBuilding = false
}

func (s *Server) rebuildLuaMuxLocked() {
	mux := chi.NewRouter()
	for _, spec := range s.luaRoutes {
		handler := s.luaRouteHandler(spec.Target, spec.Middleware)
		mux.MethodFunc(spec.Method, spec.Pattern, s.wrap(handler))
	}
	mux.NotFound(func(w http.ResponseWriter, r *http.Request) {
		s.serveStaticOr404(w, r)
	})
	s.luaMux.Store(mux)

	routes := make([]Route, 0, len(s.luaRoutes))
	for _, spec := range s.luaRoutes {
		routes = append(routes, Route{
			Method:     spec.Method,
			Pattern:    spec.Pattern,
			Handler:    spec.Target,
			Type:       "lua",
			Middleware: spec.Middleware,
		})
	}
	s.routeList.ReplaceLuaRoutes(routes)
}

func (s *Server) luaRouteHandler(target string, middleware []string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		engine := s.lua.Load()
		if engine == nil {
			http.Error(w, "lua engine not configured", http.StatusInternalServerError)
			return
		}

		body, err := readRequestBody(r.Body, s.bodyLimit)
		if err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				http.Error(w, "Request body too large", http.StatusRequestEntityTooLarge)
				return
			}
			http.Error(w, "Bad Request", http.StatusBadRequest)
			return
		}
		r.Body = io.NopCloser(bytes.NewBuffer(body))

		params := make(map[string]string)
		if chiCtx := chi.RouteContext(r.Context()); chiCtx != nil {
			for i, key := range chiCtx.URLParams.Keys {
				if i < len(chiCtx.URLParams.Values) {
					params[key] = chiCtx.URLParams.Values[i]
				}
			}
		}

		rd := &lua.RequestData{
			Request:   r,
			Body:      string(body),
			ChiParams: params,
		}

		scriptPath, funcName := splitTarget(target)
		resp, err := engine.ExecuteRouteWithMiddleware(scriptPath, funcName, middleware, rd)
		if err != nil {
			detail := GetLuaErrorDetail(err, engine.ScriptDir())
			RenderLuaError(w, r, detail, s.env)
			return
		}

		for k, v := range resp.Headers {
			w.Header().Set(k, v)
		}
		for _, c := range resp.Cookies {
			http.SetCookie(w, c)
		}
		w.WriteHeader(resp.Status)
		if resp.Body != "" {
			w.Write([]byte(resp.Body))
		}
	}
}

func splitTarget(target string) (scriptPath, funcName string) {
	parts := strings.SplitN(target, "::", 2)
	if len(parts) == 2 {
		return parts[0], parts[1]
	}
	return parts[0], "handle"
}

func (s *Server) LuaGet(pattern, scriptPath string)  { s.LuaRoute("GET", pattern, scriptPath) }
func (s *Server) LuaPost(pattern, scriptPath string) { s.LuaRoute("POST", pattern, scriptPath) }

func (s *Server) RawGet(pattern string, body string) {
	s.router.Get(pattern, s.wrap(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(body))
	}))
}

func (s *Server) wrap(handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ww := NewResponseWriter(w)
		handler(ww, r)
	}
}

func (s *Server) ListenAndServe() error {
	s.server = &http.Server{
		Addr:              s.addr,
		Handler:           s.router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       s.readTimeout,
		WriteTimeout:      s.writeTimeout,
		IdleTimeout:       s.idleTimeout,
		MaxHeaderBytes:    s.maxHeader,
	}

	return s.server.ListenAndServe()
}

// readRequestBody reads at most limit bytes; a non-positive limit means no cap.
func readRequestBody(r io.Reader, limit int64) ([]byte, error) {
	if limit <= 0 {
		return io.ReadAll(r)
	}
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, &http.MaxBytesError{Limit: limit}
	}
	return data, nil
}

func (s *Server) Shutdown(ctx context.Context) error {
	return s.server.Shutdown(ctx)
}

func JSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func ErrorJSON(w http.ResponseWriter, status int, message string) {
	JSON(w, status, map[string]string{"error": message})
}

func trimTrailingSlash(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(r.URL.Path) > 1 && r.URL.Path[len(r.URL.Path)-1] == '/' {
			r.URL.Path = r.URL.Path[:len(r.URL.Path)-1]
		}
		next.ServeHTTP(w, r)
	})
}
