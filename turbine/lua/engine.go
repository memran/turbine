package lua

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/memran/turbine/turbine/database"
	lua "github.com/yuin/gopher-lua"
)

var ErrLuaExec = errors.New("lua execution error")

type Engine struct {
	pool       *LuaStatePool
	scriptDir  string
	preloadDir string
	logger     *slog.Logger
	cache      *ScriptCache
	preloaded  bool
	mu         sync.Mutex

	globalDeps  GlobalDeps
	dbPool      *database.ConnPool
	modules     map[string]lua.LGFunction
	execTimeout time.Duration

	refCount  atomic.Int64
	closed    atomic.Bool
	closeOnce sync.Once
	closeDone chan struct{}
}

type RouteHandler func(LState, *RequestData) (int, any, error)

type RequestData struct {
	Request   *http.Request
	Body      string
	ChiParams map[string]string
}

type LState = *lua.LState

func New(scriptDir, preloadDir string, poolSize int, opts ...Option) *Engine {
	pool := NewLuaStatePool(scriptDir, preloadDir, poolSize, opts...)

	eng := &Engine{
		pool:       pool,
		scriptDir:  scriptDir,
		preloadDir: preloadDir,
		cache:      NewScriptCache(scriptDir),
		closeDone:  make(chan struct{}),
	}

	for _, opt := range opts {
		opt(eng)
	}

	pool.logger = eng.logger

	return eng
}

type Option func(*Engine)

func WithLogger(logger *slog.Logger) Option {
	return func(e *Engine) {
		e.logger = logger
	}
}

func WithGlobalDeps(deps GlobalDeps) Option {
	return func(e *Engine) {
		e.globalDeps = deps
		if e.pool != nil {
			e.pool.SetGlobalDeps(deps)
		}
	}
}

// WithExecutionTimeout aborts Lua execution that runs longer than d. A
// non-positive duration disables the guard.
func WithExecutionTimeout(d time.Duration) Option {
	return func(e *Engine) {
		e.execTimeout = d
	}
}

// applyTimeout bounds Lua execution for a single use of the state. The caller
// must invoke the returned cancel function. Values already stored on the
// context (request state, dedicated DB connection) are preserved.
func (e *Engine) applyTimeout(ls *lua.LState) func() {
	if e.execTimeout <= 0 {
		return func() {}
	}
	ctx := ls.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, e.execTimeout)
	ls.SetContext(ctx)
	return cancel
}

func (opt Option) applyToPool(p *LuaStatePool) {
	e := &Engine{pool: p}
	opt(e)
	if e.logger != nil {
		p.logger = e.logger
	}
}

func (e *Engine) Init() error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.preloaded {
		return nil
	}

	if err := e.pool.Init(); err != nil {
		return err
	}

	_ = e.pool.PreloadAllAppScripts()

	e.preloaded = true

	return nil
}

func (e *Engine) RegisterModule(name string, fn lua.LGFunction) {
	if e.modules == nil {
		e.modules = make(map[string]lua.LGFunction)
	}
	e.modules[name] = fn
	e.pool.RegisterModule(name, fn)
}

func (e *Engine) acquire() bool {
	for {
		if e.closed.Load() {
			return false
		}
		n := e.refCount.Load()
		if n < 0 {
			return false
		}
		if e.refCount.CompareAndSwap(n, n+1) {
			return true
		}
	}
}

func (e *Engine) release() {
	if e.refCount.Add(-1) == 0 && e.closed.Load() {
		e.closeOnce.Do(func() {
			e.pool.Close()
			close(e.closeDone)
		})
	}
}

func (e *Engine) Execute(script string) (lua.LValue, error) {
	if !e.acquire() {
		return nil, errors.New("engine closed")
	}
	defer e.release()

	ls := e.pool.Get()
	defer e.pool.Put(ls)
	defer e.applyTimeout(ls)()

	if err := ls.DoString(script); err != nil {
		return nil, err
	}

	if ls.GetTop() == 0 {
		return lua.LNil, nil
	}
	return ls.Get(-1), nil
}

func (e *Engine) ExecuteFile(path string) (lua.LValue, error) {
	if !e.acquire() {
		return nil, errors.New("engine closed")
	}
	defer e.release()

	ls := e.pool.Get()
	defer e.pool.Put(ls)
	defer e.applyTimeout(ls)()

	if err := e.pool.ExecuteCached(ls, path); err != nil {
		return nil, err
	}

	if ls.GetTop() == 0 {
		return lua.LNil, nil
	}
	return ls.Get(-1), nil
}

func (e *Engine) ExecuteRoute(scriptPath string, rd *RequestData) (*LuaResponse, error) {
	return e.ExecuteRouteTarget(scriptPath, "handle", rd)
}

func (e *Engine) ExecuteRouteTarget(scriptPath, funcName string, rd *RequestData) (*LuaResponse, error) {
	if !e.acquire() {
		return nil, fmt.Errorf("%w: engine closed", ErrLuaExec)
	}
	defer e.release()

	ls := e.pool.Get()
	defer e.pool.Put(ls)
	defer e.applyTimeout(ls)()

	storeRequestData(ls, rd.Request, rd.Body, rd.ChiParams)
	setRequestGlobals(ls)
	e.loadSession(ls, rd.Request)

	target := scriptPath + "::" + funcName
	fn := e.cache.GetCachedFunction(ls, target)
	if fn != nil && fn.Type() == lua.LTFunction {
		ls.Push(fn)
		if err := ls.PCall(0, 1, nil); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrLuaExec, err)
		}
		resp := readRouteResponse(ls)
		e.saveSession(ls, resp)
		return resp, nil
	}

	if strings.HasPrefix(scriptPath, "inline:") {
		return nil, fmt.Errorf("%w: inline route function not found in cache", ErrLuaExec)
	}

	if err := e.pool.ExecuteCached(ls, scriptPath); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrLuaExec, err)
	}

	fn = ls.GetGlobal(funcName)
	if fn.Type() != lua.LTFunction {
		fn = ls.GetGlobal("handle")
	}
	if fn.Type() != lua.LTFunction {
		return nil, fmt.Errorf("%w: function %s() not found in %s", ErrLuaExec, funcName, scriptPath)
	}

	ls.Push(fn)
	if err := ls.PCall(0, 1, nil); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrLuaExec, err)
	}

	resp := readRouteResponse(ls)
	e.saveSession(ls, resp)
	return resp, nil
}

func (e *Engine) ExecuteRouteWithMiddleware(scriptPath, funcName string, middleware []string, rd *RequestData) (*LuaResponse, error) {
	if !e.acquire() {
		return nil, fmt.Errorf("%w: engine closed", ErrLuaExec)
	}
	defer e.release()

	ls := e.pool.Get()
	defer e.pool.Put(ls)
	defer e.applyTimeout(ls)()

	storeRequestData(ls, rd.Request, rd.Body, rd.ChiParams)
	setRequestGlobals(ls)
	e.loadSession(ls, rd.Request)

	for _, mwName := range middleware {
		resp, err := e.executeMiddleware(ls, mwName)
		if err != nil {
			return nil, fmt.Errorf("%w: middleware %s: %v", ErrLuaExec, mwName, err)
		}
		if resp != nil {
			e.saveSession(ls, resp)
			return resp, nil
		}
	}
	resp, err := e.executeRouteHandler(ls, scriptPath, funcName)
	e.saveSession(ls, resp)
	return resp, err
}

// executeMiddleware runs one Lua middleware. It fails closed: a missing file,
// compile error, runtime error, or missing handle() is reported to the caller
// instead of being treated as "no response" (which would silently skip auth).
func (e *Engine) executeMiddleware(ls *lua.LState, mwName string) (*LuaResponse, error) {
	file := mwName + ".lua"
	mwPath := resolveMiddlewareFile(e.scriptDir, file)
	if mwPath == "" {
		return nil, fmt.Errorf("middleware file not found: %s", file)
	}

	proto, err := compileFileCached(mwPath)
	if err != nil {
		return nil, fmt.Errorf("compile: %w", err)
	}

	fn := ls.NewFunctionFromProto(proto)
	ls.Push(fn)
	if err := ls.PCall(0, 1, nil); err != nil {
		return nil, fmt.Errorf("load: %w", err)
	}

	mwTbl := ls.Get(-1)
	ls.Pop(1)
	if mwTbl.Type() != lua.LTTable {
		return nil, fmt.Errorf("middleware must return a table, got %s", mwTbl.Type())
	}

	handleFn := mwTbl.(*lua.LTable).RawGetString("handle")
	if handleFn.Type() != lua.LTFunction {
		return nil, fmt.Errorf("middleware has no handle() function")
	}

	ls.Push(handleFn)
	if err := ls.PCall(0, 1, nil); err != nil {
		return nil, fmt.Errorf("handle: %w", err)
	}

	return readMiddlewareResponse(ls), nil
}

func (e *Engine) executeRouteHandler(ls *lua.LState, scriptPath, funcName string) (*LuaResponse, error) {
	target := scriptPath + "::" + funcName
	fn := e.cache.GetCachedFunction(ls, target)
	if fn != nil && fn.Type() == lua.LTFunction {
		ls.Push(fn)
		if err := ls.PCall(0, 1, nil); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrLuaExec, err)
		}
		return readRouteResponse(ls), nil
	}

	if strings.HasPrefix(scriptPath, "inline:") {
		return nil, fmt.Errorf("%w: inline route function not found in cache", ErrLuaExec)
	}

	if err := e.pool.ExecuteCached(ls, scriptPath); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrLuaExec, err)
	}

	fn = ls.GetGlobal(funcName)
	if fn.Type() != lua.LTFunction {
		fn = ls.GetGlobal("handle")
	}
	if fn.Type() != lua.LTFunction {
		return nil, fmt.Errorf("%w: function %s() not found in %s", ErrLuaExec, funcName, scriptPath)
	}

	ls.Push(fn)
	if err := ls.PCall(0, 1, nil); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrLuaExec, err)
	}

	return readRouteResponse(ls), nil
}

func readMiddlewareResponse(ls *lua.LState) *LuaResponse {
	resp := readResponseGlobals(ls)
	resp.Cookies = readResponseCookies(ls)
	if resp.Body != "" {
		return resp
	}
	if resp.Status != 200 {
		return resp
	}
	return nil
}

func resolveMiddlewareFile(scriptDir, file string) string {
	searchPaths := []string{
		filepath.Join(scriptDir, file),
		filepath.Join(scriptDir, "middleware", file),
		filepath.Join("middleware", file),
	}
	for _, p := range searchPaths {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func readRouteResponse(ls *lua.LState) *LuaResponse {
	resp := readResponseGlobals(ls)
	resp.Cookies = readResponseCookies(ls)

	if resp.Body == "" {
		top := ls.GetTop()
		if top > 0 {
			result := ls.Get(-1)
			switch v := result.(type) {
			case *lua.LTable:
				if b := v.RawGetString("_payload"); b.Type() == lua.LTString {
					resp.Body = string(b.(lua.LString))
				}
				if b := v.RawGetString("body"); b.Type() == lua.LTString {
					resp.Body = string(b.(lua.LString))
				}
				if s := v.RawGetString("_status"); s.Type() == lua.LTNumber {
					resp.Status = int(s.(lua.LNumber))
				}
				if s := v.RawGetString("status"); s.Type() == lua.LTNumber {
					resp.Status = int(s.(lua.LNumber))
				}
			case lua.LString:
				resp.Body = string(v)
			}
			ls.Pop(1)
		}
	}

	return resp
}

func (e *Engine) loadSession(ls *lua.LState, r *http.Request) {
	if e.globalDeps.SessionHandler == nil {
		return
	}
	token, session, err := e.globalDeps.SessionHandler.Load(r)
	if err == nil && session != nil {
		storeSession(ls, token, session)
		return
	}
	token, session, err = e.globalDeps.SessionHandler.NewSession("", "", nil)
	if err == nil && session != nil {
		storeSession(ls, token, session)
		markSessionDirty(ls)
	}
}

func (e *Engine) saveSession(ls *lua.LState, resp *LuaResponse) {
	if e.globalDeps.SessionHandler == nil {
		return
	}
	if resp == nil {
		return
	}
	session, token := getSession(ls)
	if !sessionDirty(ls) {
		return
	}
	if session == nil {
		resp.Cookies = append(resp.Cookies, e.globalDeps.SessionHandler.ClearCookie())
		return
	}
	_, cookie, err := e.globalDeps.SessionHandler.Save(token, session)
	if err != nil || cookie == nil {
		return
	}
	resp.Cookies = append(resp.Cookies, cookie)
}

func (e *Engine) Call(fn string, args ...any) (lua.LValue, error) {
	if !e.acquire() {
		return nil, errors.New("engine closed")
	}
	defer e.release()

	ls := e.pool.Get()
	defer e.pool.Put(ls)
	defer e.applyTimeout(ls)()

	f := ls.GetGlobal(fn)
	if f.Type() != lua.LTFunction {
		return nil, fmt.Errorf("%w: function %s not found", ErrLuaExec, fn)
	}

	ls.Push(f)
	for _, arg := range args {
		ls.Push(goValueToLua(ls, arg))
	}

	if err := ls.PCall(len(args), 1, nil); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrLuaExec, err)
	}

	result := ls.Get(-1)
	ls.Pop(1)
	return result, nil
}

func (e *Engine) DoString(script string) error {
	if !e.acquire() {
		return errors.New("engine closed")
	}
	defer e.release()

	ls := e.pool.Get()
	defer e.pool.Put(ls)
	defer e.applyTimeout(ls)()
	return ls.DoString(script)
}

func (e *Engine) DoFile(path string) error {
	if !e.acquire() {
		return errors.New("engine closed")
	}
	defer e.release()

	ls := e.pool.Get()
	defer e.pool.Put(ls)
	defer e.applyTimeout(ls)()
	return e.pool.ExecuteCached(ls, path)
}

func (e *Engine) Close() {
	e.closed.Store(true)
	if e.refCount.Load() == 0 {
		e.closeOnce.Do(func() {
			e.pool.Close()
			close(e.closeDone)
		})
	}
	<-e.closeDone
}

func (e *Engine) SetGlobalDeps(deps GlobalDeps) {
	e.globalDeps = deps
	e.pool.SetGlobalDeps(deps)
}

func (e *Engine) SetDBPool(pool *database.ConnPool) {
	e.dbPool = pool
	e.pool.SetDBPool(pool)
}

func (e *Engine) Pool() *LuaStatePool {
	return e.pool
}

func (e *Engine) Cache() *ScriptCache {
	return e.cache
}

func (e *Engine) PreloadScriptCache() error {
	return e.pool.PreloadScriptCache(e.cache)
}

func (e *Engine) ScriptDir() string {
	return e.scriptDir
}

func (e *Engine) Fork() (*Engine, error) {
	opts := []Option{WithLogger(e.logger), WithExecutionTimeout(e.execTimeout)}
	if e.globalDeps.ConfigData != nil || e.globalDeps.ViewDir != "" || e.globalDeps.RouteRegistrar != nil {
		opts = append(opts, WithGlobalDeps(e.globalDeps))
	}
	if e.dbPool != nil {
		opts = append(opts, func(eng *Engine) {
			eng.SetDBPool(e.dbPool)
		})
	}

	newEng := New(e.scriptDir, e.preloadDir, e.pool.Size(), opts...)
	newEng.cache = e.cache.Clone()

	// Route definitions must populate the new engine's script cache, not the
	// cache owned by the engine being replaced.
	if registrar, ok := newEng.globalDeps.RouteRegistrar.(cacheRebindable); ok {
		newEng.globalDeps.RouteRegistrar = registrar.withCache(newEng.cache)
		newEng.pool.SetGlobalDeps(newEng.globalDeps)
	}

	for name, fn := range e.modules {
		newEng.RegisterModule(name, fn)
	}

	// The framework's "route" module captures a ScriptCache when it is built.
	// Re-create it against the new cache so routes.lua works whether it uses
	// the Route global or require("route").
	if _, ok := e.modules["route"]; ok {
		if registrar, ok := newEng.globalDeps.RouteRegistrar.(cacheRebindable); ok {
			newEng.RegisterModule("route", NewRouteModule(registrar.withCache(newEng.cache), newEng.scriptDir))
		}
	}

	if err := newEng.Init(); err != nil {
		newEng.Close()
		return nil, err
	}

	return newEng, nil
}
