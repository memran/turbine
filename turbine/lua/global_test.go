package lua

import (
	"testing"

	lua "github.com/yuin/gopher-lua"
)

func TestGlobalSetRequire(t *testing.T) {
	ls := lua.NewState()
	defer ls.Close()
	ls.PreloadModule("db", func(ls *lua.LState) int {
		tbl := ls.NewTable()
		tbl.RawSetString("test", lua.LString("works"))
		ls.Push(tbl)
		return 1
	})
	ls.DoString(`db = require("db")`)
	v := ls.GetGlobal("db")
	if v.Type() == lua.LTNil {
		t.Fatal("db global is nil")
	}
	tbl := v.(*lua.LTable)
	test := tbl.RawGetString("test")
	if test.String() != "works" {
		t.Fatalf("expected 'works', got %v", test)
	}
}
