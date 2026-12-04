package lua

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	lua "github.com/yuin/gopher-lua"
)

type RouteRegistrar interface {
	AddLuaRoute(method, pattern, target string, middleware ...string)
	AddInlineLuaRoute(method, pattern string, proto *lua.FunctionProto, middleware ...string)
}

func NewRouteModule(registrar RouteRegistrar, scriptDir string) lua.LGFunction {
	return func(ls *lua.LState) int {
		mod := ls.NewTable()

		registerMethod := func(method string) func(*lua.LState) int {
			return func(ls *lua.LState) int {
				start := routeStart(ls)
				pattern := ls.CheckString(start)
				arg2 := ls.Get(start + 1)
				middleware := extractMiddlewareArgs(ls, start+2)
				if arg2.Type() == lua.LTFunction {
					fn := arg2.(*lua.LFunction)
					registrar.AddInlineLuaRoute(method, pattern, fn.Proto, middleware...)
				} else {
					target := ls.CheckString(start + 1)
					registrar.AddLuaRoute(method, pattern, target, middleware...)
				}
				return 0
			}
		}

		mod.RawSetString("get", ls.NewFunction(registerMethod("GET")))
		mod.RawSetString("post", ls.NewFunction(registerMethod("POST")))
		mod.RawSetString("put", ls.NewFunction(registerMethod("PUT")))
		mod.RawSetString("patch", ls.NewFunction(registerMethod("PATCH")))
		mod.RawSetString("delete", ls.NewFunction(registerMethod("DELETE")))

		mod.RawSetString("resource", ls.NewFunction(func(ls *lua.LState) int {
			start := routeStart(ls)
			base := ls.CheckString(start)
			ctrl := ls.CheckString(start + 1)
			middleware := extractMiddlewareArgs(ls, start+2)

			routes := []struct {
				method, pattern, action string
			}{
				{"GET", base, ctrl + ".index"},
				{"GET", base + "/new", ctrl + ".new"},
				{"GET", base + "/:id", ctrl + ".show"},
				{"GET", base + "/:id/edit", ctrl + ".edit"},
				{"POST", base, ctrl + ".store"},
				{"PUT", base + "/:id", ctrl + ".update"},
				{"PATCH", base + "/:id", ctrl + ".update"},
				{"DELETE", base + "/:id", ctrl + ".destroy"},
			}

			for _, rt := range routes {
				registrar.AddLuaRoute(rt.method, rt.pattern, rt.action, middleware...)
			}
			return 0
		}))

		mod.RawSetString("group", ls.NewFunction(func(ls *lua.LState) int {
			fn := ls.CheckFunction(ls.GetTop())
			middleware := extractMiddlewareArgs(ls, 1)
			subRegistrar := newGroupRegistrar(registrar, middleware)
			_ = NewRouteModule(subRegistrar, scriptDir)(ls)
			subTbl := ls.Get(-1)
			ls.Pop(1)
			ls.Push(fn)
			ls.Push(subTbl)
			ls.Call(1, 0)
			return 0
		}))

		ls.Push(mod)
		return 1
	}
}

func extractMiddlewareArgs(ls *lua.LState, startPos int) []string {
	top := ls.GetTop()
	if top < startPos {
		return nil
	}
	m := make([]string, 0, top-startPos+1)
	for i := startPos; i <= top; i++ {
		arg := ls.Get(i)
		if arg.Type() == lua.LTString {
			m = append(m, lua.LVAsString(arg))
		}
	}
	return m
}

func resolveTarget(target string) (scriptPath, functionName string) {
	parts := strings.SplitN(target, ".", 2)
	if len(parts) < 2 {
		return parts[0] + ".lua", "handle"
	}
	functionName = parts[1]
	scriptPath = parts[0] + ".lua"
	return
}

func ResolveScriptPath(scriptDir, target string) (fullPath, functionName string) {
	file, fn := resolveTarget(target)
	return filepath.Join(scriptDir, file), fn
}

func MakeRouteRegistrar(server interface {
	LuaRoute(method, pattern, scriptPath string, middleware ...string)
}, scriptDir string, cache *ScriptCache) RouteRegistrar {
	return &luaRouteRegistrar{
		server:    server,
		scriptDir: scriptDir,
		cache:     cache,
	}
}

type cacheRebindable interface {
	withCache(*ScriptCache) RouteRegistrar
}

type luaRouteRegistrar struct {
	server interface {
		LuaRoute(method, pattern, scriptPath string, middleware ...string)
	}
	scriptDir  string
	cache      *ScriptCache
	middleware []string
}

func (r *luaRouteRegistrar) withCache(cache *ScriptCache) RouteRegistrar {
	clone := *r
	clone.cache = cache
	return &clone
}

func (r *luaRouteRegistrar) AddLuaRoute(method, pattern, target string, middleware ...string) {
	file, fn := resolveTarget(target)

	scriptPath := resolveScriptFile(r.scriptDir, file)

	if r.cache != nil {
		r.cache.Collect(target)
	}

	allMiddleware := append([]string{}, r.middleware...)
	allMiddleware = append(allMiddleware, middleware...)

	r.server.LuaRoute(method, normalizePattern(pattern), fmt.Sprintf("%s::%s", scriptPath, fn), allMiddleware...)
}

func (r *luaRouteRegistrar) AddInlineLuaRoute(method, pattern string, proto *lua.FunctionProto, middleware ...string) {
	target := "inline:" + method + ":" + pattern
	cacheKey := target + "::handle"
	if r.cache != nil {
		r.cache.StoreInlineProto(cacheKey, proto)
	}

	allMiddleware := append([]string{}, r.middleware...)
	allMiddleware = append(allMiddleware, middleware...)

	r.server.LuaRoute(method, normalizePattern(pattern), cacheKey, allMiddleware...)
}

func resolveScriptFile(scriptDir, file string) string {
	searchPaths := []string{
		filepath.Join(scriptDir, file),
		filepath.Join(scriptDir, "routes", file),
		filepath.Join("controllers", file),
	}
	for _, p := range searchPaths {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return filepath.Join(scriptDir, file)
}

type groupRegistrar struct {
	parent     RouteRegistrar
	middleware []string
}

func newGroupRegistrar(parent RouteRegistrar, middleware []string) RouteRegistrar {
	return &groupRegistrar{parent: parent, middleware: middleware}
}

func (g *groupRegistrar) withCache(cache *ScriptCache) RouteRegistrar {
	parent := g.parent
	if rebindable, ok := parent.(cacheRebindable); ok {
		parent = rebindable.withCache(cache)
	}
	return &groupRegistrar{parent: parent, middleware: g.middleware}
}

func (g *groupRegistrar) AddLuaRoute(method, pattern, target string, middleware ...string) {
	all := append([]string{}, g.middleware...)
	all = append(all, middleware...)
	g.parent.AddLuaRoute(method, pattern, target, all...)
}

func (g *groupRegistrar) AddInlineLuaRoute(method, pattern string, proto *lua.FunctionProto, middleware ...string) {
	all := append([]string{}, g.middleware...)
	all = append(all, middleware...)
	g.parent.AddInlineLuaRoute(method, pattern, proto, all...)
}

func normalizePattern(pattern string) string {
	if len(pattern) > 1 && pattern[len(pattern)-1] == '/' {
		pattern = pattern[:len(pattern)-1]
	}
	n := len(pattern)
	result := make([]byte, 0, n)
	i := 0
	for i < n {
		if pattern[i] == ':' && i+1 < n && isIdentStart(pattern[i+1]) {
			j := i + 1
			for j < n && isIdentChar(pattern[j]) {
				j++
			}
			result = append(result, '{')
			result = append(result, pattern[i+1:j]...)
			result = append(result, '}')
			i = j
		} else {
			result = append(result, pattern[i])
			i++
		}
	}
	return string(result)
}

func isIdentStart(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
}

func isIdentChar(c byte) bool {
	return isIdentStart(c) || (c >= '0' && c <= '9')
}
