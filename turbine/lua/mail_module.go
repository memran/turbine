package lua

import (
	"github.com/memran/turbine/turbine/email"
	lua "github.com/yuin/gopher-lua"
)

func buildMailGlobal(ls *lua.LState, client *email.Client) *lua.LTable {
	tbl := ls.NewTable()
	if client == nil {
		return tbl
	}

	tbl.RawSetString("send", ls.NewFunction(func(ls *lua.LState) int {
		t := ls.CheckTable(1)

		to := make([]string, 0)
		if toVal := t.RawGetString("to"); toVal.Type() == lua.LTTable {
			toVal.(*lua.LTable).ForEach(func(_, v lua.LValue) {
				to = append(to, lvToStringStatic(v))
			})
		} else if toVal.Type() == lua.LTString {
			to = append(to, string(toVal.(lua.LString)))
		}

		cc := make([]string, 0)
		if ccVal := t.RawGetString("cc"); ccVal.Type() == lua.LTTable {
			ccVal.(*lua.LTable).ForEach(func(_, v lua.LValue) {
				cc = append(cc, lvToStringStatic(v))
			})
		}

		bcc := make([]string, 0)
		if bccVal := t.RawGetString("bcc"); bccVal.Type() == lua.LTTable {
			bccVal.(*lua.LTable).ForEach(func(_, v lua.LValue) {
				bcc = append(bcc, lvToStringStatic(v))
			})
		}

		subject := lvToStringStatic(t.RawGetString("subject"))
		body := lvToStringStatic(t.RawGetString("body"))

		err := client.Send(email.Message{
			To:      to,
			Cc:      cc,
			Bcc:     bcc,
			Subject: subject,
			Body:    body,
		})
		if err != nil {
			ls.RaiseError("Mail.send(): %v", err)
			return 0
		}

		ls.Push(lua.LBool(true))
		return 1
	}))

	tbl.RawSetString("to", ls.NewFunction(func(ls *lua.LState) int {
		addr := ls.CheckString(1)
		builder := newMailBuilder(ls, client)
		builder.RawSetString("_to", lua.LString(addr))
		ls.Push(builder)
		return 1
	}))

	return tbl
}

func newMailBuilder(ls *lua.LState, client *email.Client) *lua.LTable {
	b := ls.NewTable()
	mt := ls.NewTable()

	mt.RawSetString("to", ls.NewFunction(func(ls *lua.LState) int {
		b.RawSetString("_to", lua.LString(ls.CheckString(1)))
		ls.Push(b)
		return 1
	}))

	mt.RawSetString("subject", ls.NewFunction(func(ls *lua.LState) int {
		b.RawSetString("_subject", lua.LString(ls.CheckString(1)))
		ls.Push(b)
		return 1
	}))

	mt.RawSetString("body", ls.NewFunction(func(ls *lua.LState) int {
		b.RawSetString("_body", lua.LString(ls.CheckString(1)))
		ls.Push(b)
		return 1
	}))

	mt.RawSetString("send", ls.NewFunction(func(ls *lua.LState) int {
		to := lvToStringStatic(b.RawGetString("_to"))
		subject := lvToStringStatic(b.RawGetString("_subject"))
		body := lvToStringStatic(b.RawGetString("_body"))

		if to == "" {
			ls.RaiseError("Mail: no recipient (use .to())")
			return 0
		}

		err := client.Send(email.Message{
			To:      []string{to},
			Subject: subject,
			Body:    body,
		})
		if err != nil {
			ls.RaiseError("Mail.send(): %v", err)
			return 0
		}

		ls.Push(lua.LBool(true))
		return 1
	}))

	ls.SetMetatable(b, mt)
	return b
}
