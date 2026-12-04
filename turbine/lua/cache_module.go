package lua

import (
	"time"

	"github.com/memran/turbine/turbine/cache"
	lua "github.com/yuin/gopher-lua"
)

func buildCacheGlobal(ls *lua.LState, c cache.Cache) *lua.LTable {
	tbl := ls.NewTable()
	if c == nil {
		return tbl
	}

	tbl.RawSetString("get", ls.NewFunction(func(ls *lua.LState) int {
		key := ls.CheckString(1)
		val, ok := c.Get(key)
		if !ok {
			ls.Push(lua.LNil)
			return 1
		}
		ls.Push(goValueToLua(ls, val))
		return 1
	}))

	tbl.RawSetString("set", ls.NewFunction(func(ls *lua.LState) int {
		key := ls.CheckString(1)
		val := ls.Get(2)
		ttl := time.Duration(0)
		if ls.GetTop() >= 3 {
			ttl = time.Duration(float64(ls.CheckNumber(3))) * time.Second
		}

		goVal := luaValueToGo(val)
		c.Set(key, goVal, ttl)
		return 0
	}))

	tbl.RawSetString("has", ls.NewFunction(func(ls *lua.LState) int {
		key := ls.CheckString(1)
		ls.Push(lua.LBool(c.Has(key)))
		return 1
	}))

	tbl.RawSetString("delete", ls.NewFunction(func(ls *lua.LState) int {
		key := ls.CheckString(1)
		c.Delete(key)
		return 0
	}))

	tbl.RawSetString("clear", ls.NewFunction(func(ls *lua.LState) int {
		c.Clear()
		return 0
	}))

	tbl.RawSetString("remember", ls.NewFunction(func(ls *lua.LState) int {
		key := ls.CheckString(1)
		ttl := time.Duration(float64(ls.CheckNumber(2))) * time.Second
		fn := ls.CheckFunction(3)

		val, ok := c.Get(key)
		if ok {
			ls.Push(goValueToLua(ls, val))
			return 1
		}

		ls.Push(fn)
		if err := ls.PCall(0, 1, nil); err != nil {
			ls.RaiseError("Cache.remember(): %v", err)
			return 0
		}

		result := ls.Get(-1)
		goResult := luaValueToGo(result)
		c.Set(key, goResult, ttl)
		ls.Push(result)
		return 1
	}))

	tbl.RawSetString("remember_forever", ls.NewFunction(func(ls *lua.LState) int {
		key := ls.CheckString(1)
		fn := ls.CheckFunction(2)

		val, ok := c.Get(key)
		if ok {
			ls.Push(goValueToLua(ls, val))
			return 1
		}

		ls.Push(fn)
		if err := ls.PCall(0, 1, nil); err != nil {
			ls.RaiseError("Cache.remember_forever(): %v", err)
			return 0
		}

		result := ls.Get(-1)
		goResult := luaValueToGo(result)
		c.Set(key, goResult, 0)
		ls.Push(result)
		return 1
	}))

	tbl.RawSetString("pull", ls.NewFunction(func(ls *lua.LState) int {
		key := ls.CheckString(1)
		val, ok := c.Get(key)
		if ok {
			c.Delete(key)
		}
		if !ok {
			ls.Push(lua.LNil)
			return 1
		}
		ls.Push(goValueToLua(ls, val))
		return 1
	}))

	tbl.RawSetString("add", ls.NewFunction(func(ls *lua.LState) int {
		key := ls.CheckString(1)
		if c.Has(key) {
			ls.Push(lua.LBool(false))
			return 1
		}
		val := ls.Get(2)
		ttl := time.Duration(0)
		if ls.GetTop() >= 3 {
			ttl = time.Duration(float64(ls.CheckNumber(3))) * time.Second
		}
		c.Set(key, luaValueToGo(val), ttl)
		ls.Push(lua.LBool(true))
		return 1
	}))

	return tbl
}
