package pkgbridge

import (
	"testing"

	lua "github.com/yuin/gopher-lua"
)

func TestRegisterReplacesDuplicateAndIgnoresInvalid(t *testing.T) {
	m := New(nil)
	m.Register(ModuleRegistration{})
	m.Register(ModuleRegistration{Name: "x"})

	first := func(ls *lua.LState) int { ls.Push(lua.LString("first")); return 1 }
	second := func(ls *lua.LState) int { ls.Push(lua.LString("second")); return 1 }

	m.Register(ModuleRegistration{Name: "x", Loader: first})
	m.Register(ModuleRegistration{Name: "x", Loader: second})

	mods := m.Modules()
	if len(mods) != 1 || mods[0].Name != "x" {
		t.Fatalf("modules = %#v", mods)
	}

	ls := lua.NewState()
	defer ls.Close()
	ls.Push(ls.NewFunction(mods[0].Loader))
	ls.PCall(0, 1, nil)
	if got := ls.Get(-1).String(); got != "second" {
		t.Fatalf("loader = %q, want replacement", got)
	}
}
