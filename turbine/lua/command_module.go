package lua

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	lua "github.com/yuin/gopher-lua"
)

type CommandDef struct {
	Name        string
	Description string
	Proto       *lua.FunctionProto
}

var (
	commandsMu sync.RWMutex
	commands   = make(map[string]*CommandDef)
)

func NewCommandModule() lua.LGFunction {
	return func(ls *lua.LState) int {
		ls.Push(buildCommandTable(ls))
		return 1
	}
}

func buildCommandTable(ls *lua.LState) *lua.LTable {
	tbl := ls.NewTable()

	tbl.RawSetString("define", ls.NewFunction(func(ls *lua.LState) int {
		t := ls.CheckTable(1)
		name := lvToStringStatic(t.RawGetString("name"))
		if name == "" {
			ls.RaiseError("Command.define(): 'name' is required")
			return 0
		}
		desc := lvToStringStatic(t.RawGetString("description"))
		handleVal := t.RawGetString("handle")
		if handleVal.Type() != lua.LTFunction {
			ls.RaiseError("Command.define(): 'handle' must be a function")
			return 0
		}
		handleFn := handleVal.(*lua.LFunction)

		commandsMu.Lock()
		commands[name] = &CommandDef{
			Name:        name,
			Description: desc,
			Proto:       handleFn.Proto,
		}
		commandsMu.Unlock()

		mt := ls.NewTable()
		mt.RawSetString("__tostring", ls.NewFunction(func(ls *lua.LState) int {
			ls.Push(lua.LString(name))
			return 1
		}))
		ls.SetMetatable(t, mt)

		ls.Push(t)
		return 1
	}))

	tbl.RawSetString("list", ls.NewFunction(func(ls *lua.LState) int {
		result := ls.NewTable()

		commandsMu.RLock()
		names := make([]string, 0, len(commands))
		for n := range commands {
			names = append(names, n)
		}
		commandsMu.RUnlock()

		sort.Strings(names)

		commandsMu.RLock()
		for _, n := range names {
			def := commands[n]
			entry := ls.NewTable()
			entry.RawSetString("name", lua.LString(def.Name))
			entry.RawSetString("description", lua.LString(def.Description))
			result.Append(entry)
		}
		commandsMu.RUnlock()

		ls.Push(result)
		return 1
	}))

	tbl.RawSetString("run", ls.NewFunction(func(ls *lua.LState) int {
		name := ls.CheckString(1)
		payload := lua.LNil
		if ls.GetTop() >= 2 {
			payload = ls.Get(2)
		}

		commandsMu.RLock()
		def, ok := commands[name]
		commandsMu.RUnlock()

		if !ok {
			ls.RaiseError("Command.run('%s'): not found", name)
			return 0
		}

		top := ls.GetTop()
		fn := ls.NewFunctionFromProto(def.Proto)
		ls.Push(fn)
		if payload != lua.LNil {
			ls.Push(payload)
		} else {
			ls.Push(ls.NewTable())
		}

		if err := ls.PCall(1, lua.MultRet, nil); err != nil {
			ls.RaiseError("Command.run('%s'): %v", name, err)
			return 0
		}

		// PCall leaves the results above the caller's stack; account for the
		// arguments already present when computing how many were returned.
		n := ls.GetTop() - top
		if n <= 0 {
			ls.Push(lua.LNil)
			return 1
		}
		ls.Push(ls.Get(-n))
		return 1
	}))

	return tbl
}

func buildCommandGlobal(ls *lua.LState) *lua.LTable {
	return buildCommandTable(ls)
}

func DiscoverCommands(engine *Engine, commandsDir string) error {
	entries, err := os.ReadDir(commandsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("reading commands directory: %w", err)
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".lua") {
			continue
		}
		path := filepath.Join(commandsDir, entry.Name())
		if _, err := engine.ExecuteFile(path); err != nil {
			return fmt.Errorf("command %s: %w", entry.Name(), err)
		}
	}

	return nil
}

func ListCommands() []*CommandDef {
	commandsMu.RLock()
	defer commandsMu.RUnlock()

	names := make([]string, 0, len(commands))
	for n := range commands {
		names = append(names, n)
	}
	sort.Strings(names)

	result := make([]*CommandDef, len(names))
	for i, n := range names {
		result[i] = commands[n]
	}
	return result
}

func RunCommand(ls *lua.LState, name string, payload *lua.LTable) (lua.LValue, error) {
	commandsMu.RLock()
	def, ok := commands[name]
	commandsMu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("unknown command '%s'", name)
	}

	top := ls.GetTop()
	fn := ls.NewFunctionFromProto(def.Proto)
	ls.Push(fn)
	if payload != nil {
		ls.Push(payload)
	} else {
		ls.Push(ls.NewTable())
	}

	if err := ls.PCall(1, lua.MultRet, nil); err != nil {
		return nil, fmt.Errorf("command '%s': %w", name, err)
	}

	n := ls.GetTop() - top
	if n <= 0 {
		return lua.LNil, nil
	}
	return ls.Get(-n), nil
}
