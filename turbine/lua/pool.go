package lua

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/memran/go-consolekit/console"
	"github.com/memran/turbine/turbine/database"
	lua "github.com/yuin/gopher-lua"
	"github.com/yuin/gopher-lua/parse"
)

type stateConnKey struct{}

type LuaStatePool struct {
	pool       chan *lua.LState
	poolSize   int
	logger     *slog.Logger
	scriptDir  string
	preloadDir string
	modules    map[string]lua.LGFunction
	globalDeps GlobalDeps
	dbPool     *database.ConnPool
	mu         sync.RWMutex
	closed     atomic.Bool
}

type queryProtoKey struct{}

var globalProtoStores sync.Map

func getProtoStore(ls *lua.LState) *queryProtoStore {
	store, _ := globalProtoStores.LoadOrStore(ls, &queryProtoStore{
		protos: make(map[string]*lua.LTable),
		metas:  make(map[string]*lua.LTable),
	})
	return store.(*queryProtoStore)
}

func freeProtoStore(ls *lua.LState) {
	globalProtoStores.Delete(ls)
}

func StateConn(ls *lua.LState) *sql.Conn {
	ctx := ls.Context()
	if ctx == nil {
		return nil
	}
	conn, _ := ctx.Value(stateConnKey{}).(*sql.Conn)
	return conn
}

func NewLuaStatePool(scriptDir, preloadDir string, poolSize int, opts ...Option) *LuaStatePool {
	if poolSize <= 0 {
		poolSize = runtime.NumCPU() * 4
	}
	if poolSize < 2 {
		poolSize = 2
	}

	p := &LuaStatePool{
		pool:       make(chan *lua.LState, poolSize),
		poolSize:   poolSize,
		scriptDir:  scriptDir,
		preloadDir: preloadDir,
		modules:    make(map[string]lua.LGFunction),
	}

	for _, opt := range opts {
		opt.applyToPool(p)
	}

	return p
}

func (p *LuaStatePool) Init() error {
	p.mu.Lock()
	poolSize := p.poolSize
	p.mu.Unlock()

	for i := 0; i < poolSize; i++ {
		ls := p.newState()

		if p.preloadDir != "" {
			if err := p.preloadScripts(ls); err != nil && p.logger != nil {
				p.logger.Warn("preload scripts failed on state", "index", i, "error", err)
			}
		}

		p.pool <- ls
	}

	return nil
}

func (p *LuaStatePool) Get() *lua.LState {
	ls := <-p.pool
	if p.dbPool != nil {
		if conn := p.dbPool.Get(); conn != nil {
			newCtx := context.WithValue(context.Background(), stateConnKey{}, conn)
			if rs := getRequestState(ls); rs != nil {
				newCtx = context.WithValue(newCtx, requestCtxKey{}, rs)
			}
			ls.SetContext(newCtx)
		}
	}
	return ls
}

func (p *LuaStatePool) Put(ls *lua.LState) {
	// A script that called db.begin() but never committed/rolled back leaves an
	// open transaction on the connection; roll it back before reuse.
	if tx := getStateTx(ls); tx != nil {
		_ = tx.Rollback()
		setStateTx(ls, nil)
	}

	if p.dbPool != nil {
		ctx := ls.Context()
		if ctx != nil {
			if conn, ok := ctx.Value(stateConnKey{}).(*sql.Conn); ok && conn != nil {
				p.dbPool.Put(conn)
			}
		}
	}
	// Always drop the per-request context (including any execution deadline)
	// so a reused state never inherits a stale connection or an expired
	// timeout. Request state is kept because it is reset per request.
	rs := getRequestState(ls)
	newCtx := context.Background()
	if rs != nil {
		newCtx = context.WithValue(newCtx, requestCtxKey{}, rs)
	}
	ls.SetContext(newCtx)

	clearRequestGlobals(ls)
	if p.closed.Load() {
		freeProtoStore(ls)
		freeStateCache(ls)
		ls.Close()
		return
	}
	p.pool <- ls
}

func (p *LuaStatePool) Close() {
	p.closed.Store(true)
	for {
		select {
		case ls := <-p.pool:
			freeProtoStore(ls)
			freeStateCache(ls)
			ls.Close()
		default:
			return
		}
	}
}

func (p *LuaStatePool) RegisterModule(name string, fn lua.LGFunction) {
	p.mu.Lock()
	p.modules[name] = fn
	p.mu.Unlock()
}

func (p *LuaStatePool) SetGlobalDeps(deps GlobalDeps) {
	p.mu.Lock()
	p.globalDeps = deps
	p.mu.Unlock()
}

func (p *LuaStatePool) Size() int {
	return p.poolSize
}

func (p *LuaStatePool) IdleCount() int {
	return len(p.pool)
}

func (p *LuaStatePool) ScriptDir() string {
	return p.scriptDir
}

func (p *LuaStatePool) newState() *lua.LState {
	ls := lua.NewState(lua.Options{
		SkipOpenLibs: false,
	})

	p.mu.RLock()
	for name, fn := range p.modules {
		ls.PreloadModule(name, fn)
	}
	deps := p.globalDeps
	p.mu.RUnlock()

	setStaticGlobals(ls, deps)

	return ls
}

func (p *LuaStatePool) preloadScripts(ls *lua.LState) error {
	entries, err := os.ReadDir(p.preloadDir)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if console.File(entry.Name()).Extension() != ".lua" {
			continue
		}

		path := filepath.Join(p.preloadDir, entry.Name())
		proto, err := compileFile(path)
		if err != nil {
			return fmt.Errorf("compile %s: %w", entry.Name(), err)
		}

		fn := ls.NewFunctionFromProto(proto)
		ls.Push(fn)
		if err := ls.PCall(0, lua.MultRet, nil); err != nil {
			return fmt.Errorf("execute %s: %w", entry.Name(), err)
		}
	}

	return nil
}

func (p *LuaStatePool) PreloadAllAppScripts() error {
	entries, err := os.ReadDir(p.scriptDir)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if !strings.HasSuffix(entry.Name(), ".lua") {
			continue
		}

		path := filepath.Join(p.scriptDir, entry.Name())
		_, err := compileFile(path)
		if err != nil {
			return fmt.Errorf("compile %s: %w", entry.Name(), err)
		}
	}

	return nil
}

var protoCache sync.Map

func ClearProtoCache(path string) {
	protoCache.Delete(path)
}

func compileFileCached(path string) (*lua.FunctionProto, error) {
	if cached, ok := protoCache.Load(path); ok {
		return cached.(*lua.FunctionProto), nil
	}

	proto, err := compileFile(path)
	if err != nil {
		return nil, err
	}

	protoCache.Store(path, proto)
	return proto, nil
}

func compileFile(path string) (*lua.FunctionProto, error) {
	data, err := console.File(path).Read()
	if err != nil {
		return nil, err
	}

	reader := strings.NewReader(data)
	chunk, err := parse.Parse(reader, path)
	if err != nil {
		return nil, err
	}

	return lua.Compile(chunk, path)
}

func clearRequestGlobals(ls *lua.LState) {
	ls.SetTop(0)
}

func (p *LuaStatePool) SetDBPool(pool *database.ConnPool) {
	p.mu.Lock()
	p.dbPool = pool
	p.mu.Unlock()
}

func (p *LuaStatePool) PreloadScriptCache(cache *ScriptCache) error {
	stateCount := 0
	for {
		ls := <-p.pool
		stateCount++
		if err := cache.PreloadForState(ls); err != nil {
			p.pool <- ls
			return err
		}
		p.pool <- ls
		if stateCount >= p.poolSize {
			break
		}
	}
	if p.logger != nil {
		p.logger.Debug("script cache preloaded on all states", "states", stateCount, "targets", len(cache.Targets()))
	}
	return nil
}

func (p *LuaStatePool) ExecuteCached(ls *lua.LState, path string) error {
	proto, err := compileFileCached(path)
	if err != nil {
		return fmt.Errorf("compile %s: %w", path, err)
	}

	fn := ls.NewFunctionFromProto(proto)
	ls.Push(fn)
	return ls.PCall(0, lua.MultRet, nil)
}
