package lua

import (
	"context"

	"github.com/memran/go-consolekit/console"
	lua "github.com/yuin/gopher-lua"
)

type consoleCtxKey struct{}

func SetConsoleOnState(ls *lua.LState, ctx *console.Context) {
	existingCtx := ls.Context()
	if existingCtx == nil {
		existingCtx = context.Background()
	}
	newCtx := context.WithValue(existingCtx, consoleCtxKey{}, ctx)
	ls.SetContext(newCtx)
}

func getConsole(ls *lua.LState) *console.Context {
	ctx := ls.Context()
	if ctx == nil {
		return nil
	}
	if c, ok := ctx.Value(consoleCtxKey{}).(*console.Context); ok {
		return c
	}
	return nil
}

func buildConsoleGlobal(ls *lua.LState) *lua.LTable {
	tbl := ls.NewTable()

	tbl.RawSetString("ask", ls.NewFunction(func(ls *lua.LState) int {
		prompt := ls.CheckString(1)
		c := getConsole(ls)
		if c == nil {
			ls.RaiseError("Console.ask(): not available in this context")
			return 0
		}
		result := c.Input().Ask(prompt).Run()
		ls.Push(lua.LString(result))
		return 1
	}))

	tbl.RawSetString("secret", ls.NewFunction(func(ls *lua.LState) int {
		prompt := ls.CheckString(1)
		c := getConsole(ls)
		if c == nil {
			ls.RaiseError("Console.secret(): not available in this context")
			return 0
		}
		result := c.Input().Secret(prompt).Run()
		ls.Push(lua.LString(result))
		return 1
	}))

	tbl.RawSetString("confirm", ls.NewFunction(func(ls *lua.LState) int {
		prompt := ls.CheckString(1)
		var defaultVal bool
		if ls.GetTop() >= 2 {
			defaultVal = lua.LVAsBool(ls.Get(2))
		}
		c := getConsole(ls)
		if c == nil {
			ls.RaiseError("Console.confirm(): not available in this context")
			return 0
		}
		result := c.Input().Confirm(prompt).Default(defaultVal).Run()
		ls.Push(lua.LBool(result))
		return 1
	}))

	tbl.RawSetString("select", ls.NewFunction(func(ls *lua.LState) int {
		prompt := ls.CheckString(1)
		optsTbl := ls.CheckTable(2)
		opts := make([]string, 0, optsTbl.Len())
		optsTbl.ForEach(func(_, v lua.LValue) {
			opts = append(opts, lvToStringStatic(v))
		})
		var defaultVal string
		if ls.GetTop() >= 3 {
			defaultVal = lvToStringStatic(ls.Get(3))
		}
		c := getConsole(ls)
		if c == nil {
			ls.RaiseError("Console.select(): not available in this context")
			return 0
		}
		b := c.Input().Select(prompt).Options(opts...)
		if defaultVal != "" {
			b = b.Default(defaultVal)
		}
		result := b.Run()
		ls.Push(lua.LString(result))
		return 1
	}))

	tbl.RawSetString("success", ls.NewFunction(func(ls *lua.LState) int {
		text := ls.CheckString(1)
		if c := getConsole(ls); c != nil {
			c.Success(text)
		}
		return 0
	}))

	tbl.RawSetString("info", ls.NewFunction(func(ls *lua.LState) int {
		text := ls.CheckString(1)
		if c := getConsole(ls); c != nil {
			c.Info(text)
		}
		return 0
	}))

	tbl.RawSetString("warning", ls.NewFunction(func(ls *lua.LState) int {
		text := ls.CheckString(1)
		if c := getConsole(ls); c != nil {
			c.Warning(text)
		}
		return 0
	}))

	tbl.RawSetString("error", ls.NewFunction(func(ls *lua.LState) int {
		text := ls.CheckString(1)
		if c := getConsole(ls); c != nil {
			c.Error(text)
		}
		return 0
	}))

	tbl.RawSetString("line", ls.NewFunction(func(ls *lua.LState) int {
		text := ls.CheckString(1)
		if c := getConsole(ls); c != nil {
			c.Line(text)
		}
		return 0
	}))

	tbl.RawSetString("table", ls.NewFunction(func(ls *lua.LState) int {
		headersTbl := ls.CheckTable(1)
		rowsTbl := ls.CheckTable(2)

		c := getConsole(ls)
		if c == nil {
			ls.RaiseError("Console.table(): not available in this context")
			return 0
		}

		headers := make([]string, 0, headersTbl.Len())
		headersTbl.ForEach(func(_, v lua.LValue) {
			headers = append(headers, lvToStringStatic(v))
		})

		t := c.Output().Table().Headers(headers...)
		rowsTbl.ForEach(func(_, rowVal lua.LValue) {
			if rowVal.Type() == lua.LTTable {
				rowTbl := rowVal.(*lua.LTable)
				cells := make([]string, 0, rowTbl.Len())
				rowTbl.ForEach(func(_, cell lua.LValue) {
					cells = append(cells, lvToStringStatic(cell))
				})
				t.Row(cells...)
			}
		})
		t.Render()
		return 0
	}))

	tbl.RawSetString("spinner", ls.NewFunction(func(ls *lua.LState) int {
		text := ls.CheckString(1)

		c := getConsole(ls)
		if c == nil {
			ls.RaiseError("Console.spinner(): not available in this context")
			return 0
		}

		sp := c.Output().Spinner(text)
		sp.Start()

		spinnerTbl := ls.NewTable()
		spinnerTbl.RawSetString("success", ls.NewFunction(func(ls *lua.LState) int {
			msg := ""
			if ls.GetTop() >= 1 {
				msg = lvToStringStatic(ls.Get(1))
			}
			if msg != "" {
				sp.Success(msg)
			} else {
				sp.Success("Done")
			}
			return 0
		}))
		spinnerTbl.RawSetString("error", ls.NewFunction(func(ls *lua.LState) int {
			msg := ""
			if ls.GetTop() >= 1 {
				msg = lvToStringStatic(ls.Get(1))
			}
			if msg != "" {
				sp.Error(msg)
			} else {
				sp.Error("Failed")
			}
			return 0
		}))
		spinnerTbl.RawSetString("update", ls.NewFunction(func(ls *lua.LState) int {
			msg := ls.CheckString(1)
			sp.UpdateText(msg)
			return 0
		}))

		ls.Push(spinnerTbl)
		return 1
	}))

	return tbl
}
