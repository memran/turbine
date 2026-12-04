package lua

import (
	"testing"

	lua "github.com/yuin/gopher-lua"
)

// A one-element Lua table is a sequence. It used to be converted to a map,
// which made whereIn({x}) drop the filter entirely.
func TestTblIsArraySingleElement(t *testing.T) {
	ls := lua.NewState()
	defer ls.Close()

	tbl := ls.NewTable()
	tbl.Append(lua.LNumber(5))

	if !tblIsArray(tbl) {
		t.Fatal("one-element table should be treated as an array")
	}
	got, ok := luaToGo(tbl).([]any)
	if !ok || len(got) != 1 {
		t.Fatalf("luaToGo = %#v, want []any{5}", luaToGo(tbl))
	}
}

func TestNormalizeInValues(t *testing.T) {
	if got := normalizeInValues([]any{1}); len(got) != 1 {
		t.Fatalf("slice changed: %#v", got)
	}
	if got := normalizeInValues(map[string]any{}); len(got) != 0 {
		t.Fatalf("empty table should become empty slice, got %#v", got)
	}
	if got := normalizeInValues(nil); len(got) != 0 {
		t.Fatalf("nil should become empty slice, got %#v", got)
	}
}

// Command.run used to return the command name instead of the handler result
// because it counted the caller's stack slots as return values.
func TestCommandRunReturnsHandlerResult(t *testing.T) {
	ls := lua.NewState()
	defer ls.Close()

	ls.SetGlobal("Command", buildCommandTable(ls))

	script := `
		Command.define{
			name = "audit_echo",
			handle = function(payload)
				return "result-" .. payload.kind
			end,
		}
		audit_result = Command.run("audit_echo", { kind = "x" })
	`
	if err := ls.DoString(script); err != nil {
		t.Fatalf("script: %v", err)
	}

	got := lua.LVAsString(ls.GetGlobal("audit_result"))
	if got != "result-x" {
		t.Fatalf("Command.run returned %q, want %q", got, "result-x")
	}
}

func TestCryptoRandomHex(t *testing.T) {
	ls := lua.NewState()
	defer ls.Close()

	ls.SetGlobal("Crypto", buildCryptoGlobal(ls))
	script := `
		local a = Crypto.random_hex(8)
		local b = Crypto.random_hex(8)
		assert(#a == 16, "expected 16 hex chars, got " .. #a)
		assert(a ~= b, "tokens must differ")
	`
	if err := ls.DoString(script); err != nil {
		t.Fatalf("crypto test failed: %v", err)
	}
}

func TestIsRawSelectQueryIgnoresLeadingComments(t *testing.T) {
	cases := []struct {
		query string
		want  bool
	}{
		{"SELECT * FROM users", true},
		{"  select 1", true},
		{"-- note\nSELECT 1", true},
		{"/* note */ SELECT 1", true},
		{"PRAGMA table_info(users)", true},
		{"INSERT INTO users VALUES (1)", false},
		{"-- only a comment", false},
		// CTEs: the statement after the WITH clause decides.
		{"WITH x AS (SELECT 1) SELECT * FROM x", true},
		{"WITH a AS (SELECT 1), b AS (SELECT 2) SELECT * FROM a", true},
		{"WITH x AS MATERIALIZED (SELECT 1) DELETE FROM users", false},
		{"WITH RECURSIVE x(n) AS (SELECT 1) UPDATE users SET n = 1", false},
		{"WITH x AS (SELECT ')') SELECT 1", true},
		{"WITH x AS (SELECT 1) INSERT INTO users SELECT * FROM x", false},
	}
	for _, tc := range cases {
		if got := isRawSelectQuery(tc.query); got != tc.want {
			t.Errorf("isRawSelectQuery(%q) = %v, want %v", tc.query, got, tc.want)
		}
	}
}
