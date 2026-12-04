package lua

import (
	"os"
	"path/filepath"
	"sync"

	lua "github.com/yuin/gopher-lua"
)

type HandlerKey struct {
	ScriptPath string
	FuncName   string
}

type ScriptCache struct {
	scriptDir    string
	targets      map[string]HandlerKey
	inlineProtos map[string]*lua.FunctionProto
	mu           sync.RWMutex
}

var stateCaches sync.Map // *lua.LState → *stateFuncCache

type stateFuncCache struct {
	funcs map[string]lua.LValue
}

func NewScriptCache(scriptDir string) *ScriptCache {
	return &ScriptCache{
		scriptDir:    scriptDir,
		targets:      make(map[string]HandlerKey),
		inlineProtos: make(map[string]*lua.FunctionProto),
	}
}

func (c *ScriptCache) Collect(target string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, ok := c.targets[target]; ok {
		return
	}

	file, fn := resolveTarget(target)
	path := resolveScriptFile(c.scriptDir, file)

	if _, err := os.Stat(path); err != nil {
		return
	}

	key := path + "::" + fn
	if _, ok := c.targets[key]; ok {
		return
	}

	c.targets[key] = HandlerKey{ScriptPath: path, FuncName: fn}
}

func (c *ScriptCache) StoreInlineProto(key string, proto *lua.FunctionProto) {
	c.mu.Lock()
	c.inlineProtos[key] = proto
	c.mu.Unlock()
}

func (c *ScriptCache) PreloadForState(ls *lua.LState) error {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if len(c.targets) == 0 && len(c.inlineProtos) == 0 {
		return nil
	}

	cache := &stateFuncCache{funcs: make(map[string]lua.LValue)}

	type controllerResult struct {
		path string
		tbl  *lua.LTable
	}
	loaded := make(map[string]*lua.LTable)

	for target, hk := range c.targets {
		file := filepath.Base(hk.ScriptPath)

		tbl, ok := loaded[file]
		if !ok {
			proto, err := compileFileCached(hk.ScriptPath)
			if err != nil {
				return err
			}
			fn := ls.NewFunctionFromProto(proto)
			ls.Push(fn)
			if err := ls.PCall(0, 1, nil); err != nil {
				return err
			}
			result := ls.Get(-1)
			ls.Pop(1)

			var hasTbl bool
			tbl, hasTbl = result.(*lua.LTable)
			if !hasTbl {
				tbl = ls.NewTable()
			}
			loaded[file] = tbl
			_ = controllerResult{}
		}

		if fnVal := tbl.RawGetString(hk.FuncName); fnVal.Type() == lua.LTFunction {
			cache.funcs[target] = fnVal
		}
	}

	for key, proto := range c.inlineProtos {
		fn := ls.NewFunctionFromProto(proto)
		cache.funcs[key] = fn
	}

	stateCaches.Store(ls, cache)
	return nil
}

func (c *ScriptCache) GetCachedFunction(ls *lua.LState, target string) lua.LValue {
	sc, _ := stateCaches.Load(ls)
	if sc == nil {
		return nil
	}
	cache := sc.(*stateFuncCache)
	return cache.funcs[target]
}

func (c *ScriptCache) Clone() *ScriptCache {
	c.mu.RLock()
	defer c.mu.RUnlock()
	clone := &ScriptCache{
		scriptDir:    c.scriptDir,
		targets:      make(map[string]HandlerKey, len(c.targets)),
		inlineProtos: make(map[string]*lua.FunctionProto, len(c.inlineProtos)),
	}
	for k, v := range c.targets {
		clone.targets[k] = v
	}
	for k, v := range c.inlineProtos {
		clone.inlineProtos[k] = v
	}
	return clone
}

func (c *ScriptCache) Targets() map[string]HandlerKey {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make(map[string]HandlerKey, len(c.targets))
	for k, v := range c.targets {
		out[k] = v
	}
	return out
}

func freeStateCache(ls *lua.LState) {
	stateCaches.Delete(ls)
}
