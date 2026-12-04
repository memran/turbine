package http

import (
	"net/http"
	"reflect"
	"runtime"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"
)

type Handler func(*Context) error

type Middleware func(Handler) Handler

type Route struct {
	Method     string   `json:"method"`
	Pattern    string   `json:"pattern"`
	Handler    string   `json:"handler"`
	Type       string   `json:"type"`
	Middleware []string `json:"middleware,omitempty"`
}

type Router struct {
	mux    *chi.Mux
	prefix string
	mu     sync.RWMutex
	routes []Route
}

func NewRouter(mux *chi.Mux) *Router {
	return &Router{mux: mux}
}

func (r *Router) Group(fn func(sub *Router)) *Router {
	sub := &Router{
		mux:    r.mux,
		prefix: r.prefix,
	}
	fn(sub)
	return r
}

func (r *Router) Prefix(prefix string) *Router {
	return &Router{
		mux:    r.mux,
		prefix: r.prefix + prefix,
	}
}

func (r *Router) Use(mwf ...any) {
	for _, m := range mwf {
		switch v := m.(type) {
		case func(http.Handler) http.Handler:
			r.mux.Use(v)
		case Middleware:
			r.mux.Use(r.toHTTPMiddleware(v))
		}
	}
}

func (r *Router) Get(pattern string, handler Handler) {
	r.addRoute("GET", pattern, handler, "go")
}

func (r *Router) Post(pattern string, handler Handler) {
	r.addRoute("POST", pattern, handler, "go")
}

func (r *Router) Put(pattern string, handler Handler) {
	r.addRoute("PUT", pattern, handler, "go")
}

func (r *Router) Patch(pattern string, handler Handler) {
	r.addRoute("PATCH", pattern, handler, "go")
}

func (r *Router) Delete(pattern string, handler Handler) {
	r.addRoute("DELETE", pattern, handler, "go")
}

func (r *Router) Head(pattern string, handler Handler) {
	r.addRoute("HEAD", pattern, handler, "go")
}

func (r *Router) Options(pattern string, handler Handler) {
	r.addRoute("OPTIONS", pattern, handler, "go")
}

func (r *Router) Any(pattern string, handler Handler) {
	for _, method := range []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"} {
		r.addRoute(method, pattern, handler, "go")
	}
}

func (r *Router) Static(prefix, root string) {
	fs := http.FileServer(http.Dir(root))
	fullPrefix := r.prefix + prefix
	r.mux.Handle(fullPrefix+"*", http.StripPrefix(fullPrefix, fs))
	r.AddStatic(prefix, root)
}

// AddStatic records a static mount for route listing without registering a chi
// wildcard. Server uses this so Lua routes can be swapped at runtime.
func (r *Router) AddStatic(prefix, root string) {
	fullPrefix := r.prefix + prefix
	r.mu.Lock()
	r.routes = append(r.routes, Route{
		Method: "GET", Pattern: fullPrefix + "*",
		Handler: "static: " + root, Type: "go",
	})
	r.mu.Unlock()
}

func (r *Router) addRoute(method, pattern string, handler Handler, routeType string) {
	fullPattern := r.prefix + pattern

	r.mux.MethodFunc(method, fullPattern, func(w http.ResponseWriter, req *http.Request) {
		ww := NewResponseWriter(w)
		ctx := NewContext(ww, req)
		if err := handler(ctx); err != nil {
			JSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
	})

	handlerName := handlerName(handler)
	if routeType == "go" && handlerName == "" {
		handlerName = "handler"
	}

	r.mu.Lock()
	r.routes = append(r.routes, Route{
		Method: method, Pattern: fullPattern,
		Handler: handlerName, Type: routeType,
	})
	r.mu.Unlock()
}

func (r *Router) AddLuaRoute(method, pattern, target string, middleware ...string) {
	fullPattern := r.prefix + pattern
	r.mu.Lock()
	r.routes = append(r.routes, Route{
		Method:     method,
		Pattern:    fullPattern,
		Handler:    target,
		Type:       "lua",
		Middleware: middleware,
	})
	r.mu.Unlock()
}

// ReplaceLuaRoutes swaps the Lua route metadata while preserving Go/static
// routes. The HTTP handlers live in Server's dedicated Lua mux.
func (r *Router) ReplaceLuaRoutes(routes []Route) {
	r.mu.Lock()
	defer r.mu.Unlock()

	kept := make([]Route, 0, len(r.routes)+len(routes))
	for _, route := range r.routes {
		if route.Type != "lua" {
			kept = append(kept, route)
		}
	}
	r.routes = append(kept, routes...)
}

func (r *Router) Routes() []Route {
	r.mu.RLock()
	defer r.mu.RUnlock()
	cp := make([]Route, len(r.routes))
	copy(cp, r.routes)
	return cp
}

func (r *Router) toHTTPMiddleware(mw Middleware) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			ctx := NewContext(NewResponseWriter(w), req)
			var nextErr error
			nextHandler := func(c *Context) error {
				next.ServeHTTP(c.Response, c.Request)
				return nil
			}
			nextErr = mw(nextHandler)(ctx)
			if nextErr != nil {
				JSON(w, http.StatusInternalServerError, map[string]string{"error": nextErr.Error()})
			}
		})
	}
}

func handlerName(h Handler) string {
	ptr := reflect.ValueOf(h).Pointer()
	fn := runtime.FuncForPC(ptr)
	if fn == nil {
		return ""
	}
	name := fn.Name()
	if idx := strings.LastIndex(name, "."); idx >= 0 && idx+1 < len(name) {
		name = name[idx+1:]
	}
	name = strings.TrimSuffix(name, "-fm")
	return name
}
