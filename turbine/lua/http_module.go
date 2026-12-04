package lua

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/memran/go-consolekit/console"
	lua "github.com/yuin/gopher-lua"
)

// defaultHTTPTimeout bounds outbound HTTP calls made from Lua so a hung
// upstream cannot pin a pooled Lua state forever.
const (
	defaultHTTPTimeout          = 30 * time.Second
	defaultHTTPMaxResponseBytes = 10 << 20
)

func buildHTTPGlobal(ls *lua.LState, timeout time.Duration, maxResponseBytes int64) *lua.LTable {
	if timeout <= 0 {
		timeout = defaultHTTPTimeout
	}
	if maxResponseBytes == 0 {
		maxResponseBytes = defaultHTTPMaxResponseBytes
	}

	tbl := ls.NewTable()

	for _, method := range []string{"get", "post", "put", "patch", "delete", "head"} {
		method := method
		hasBody := method == "post" || method == "put" || method == "patch"

		tbl.RawSetString(method, ls.NewFunction(func(ls *lua.LState) int {
			url := ls.CheckString(1)

			builder := console.Http()
			builder.Timeout(timeout)
			if maxResponseBytes > 0 {
				builder.MaxResponseBytes(maxResponseBytes)
			}
			var body any

			if ls.GetTop() >= 2 {
				opts := ls.CheckTable(2)
				builder, body = applyHTTPOptions(builder, opts, hasBody)
			}

			var resp *console.Response
			var err error

			switch method {
			case "get":
				resp, err = builder.Get(url)
			case "post":
				if body != nil {
					resp, err = builder.Post(url, body)
				} else {
					resp, err = builder.Post(url)
				}
			case "put":
				if body != nil {
					resp, err = builder.Put(url, body)
				} else {
					resp, err = builder.Put(url)
				}
			case "patch":
				if body != nil {
					resp, err = builder.Patch(url, body)
				} else {
					resp, err = builder.Patch(url)
				}
			case "delete":
				resp, err = builder.Delete(url)
			case "head":
				resp, err = builder.Head(url)
			}

			if err != nil {
				ls.RaiseError("Http.%s(): %v", method, err)
				return 0
			}

			ls.Push(httpResponseToLua(ls, resp))
			return 1
		}))
	}

	return tbl
}

func applyHTTPOptions(builder *console.HttpClient, opts *lua.LTable, wantsBody bool) (*console.HttpClient, any) {
	if hdr := opts.RawGetString("headers"); hdr.Type() == lua.LTTable {
		hdr.(*lua.LTable).ForEach(func(k, v lua.LValue) {
			builder.WithHeader(lvToStringStatic(k), lvToStringStatic(v))
		})
	}

	if t := opts.RawGetString("token"); t.Type() == lua.LTString {
		builder.WithToken(string(t.(lua.LString)))
	}

	if a := opts.RawGetString("auth"); a.Type() == lua.LTTable {
		at := a.(*lua.LTable)
		user := lvToStringStatic(at.RawGetString("username"))
		pass := lvToStringStatic(at.RawGetString("password"))
		if user != "" {
			builder.WithBasicAuth(user, pass)
		}
	}

	if t := opts.RawGetString("timeout"); t.Type() == lua.LTNumber {
		builder.Timeout(time.Duration(float64(t.(lua.LNumber))) * time.Second)
	}

	if m := opts.RawGetString("max_response_bytes"); m.Type() == lua.LTNumber {
		builder.MaxResponseBytes(int64(m.(lua.LNumber)))
	}

	if q := opts.RawGetString("query"); q.Type() == lua.LTTable {
		q.(*lua.LTable).ForEach(func(k, v lua.LValue) {
			builder.WithQuery(lvToStringStatic(k), lvToStringStatic(v))
		})
	}

	if r := opts.RawGetString("retry"); r.Type() == lua.LTNumber {
		delay := 1
		if d := opts.RawGetString("retry_delay"); d.Type() == lua.LTNumber {
			delay = int(float64(d.(lua.LNumber)))
		}
		builder.Retry(int(float64(r.(lua.LNumber))), time.Duration(delay)*time.Second)
	}

	if ct := opts.RawGetString("content_type"); ct.Type() == lua.LTString {
		builder.ContentType(string(ct.(lua.LString)))
	}

	if j := opts.RawGetString("base_url"); j.Type() == lua.LTString {
		builder.BaseURL(string(j.(lua.LString)))
	}

	if wantsBody {
		if j := opts.RawGetString("json"); j.Type() == lua.LTTable {
			builder.AsJSON()
			goData := luaValueToGo(j)
			js, err := json.Marshal(goData)
			if err == nil {
				return builder, string(js)
			}
			return builder, goData
		}
		if b := opts.RawGetString("body"); b != lua.LNil {
			return builder, lvToStringStatic(b)
		}
	}

	return builder, nil
}

func httpResponseToLua(ls *lua.LState, resp *console.Response) *lua.LTable {
	tbl := ls.NewTable()

	tbl.RawSetString("status", lua.LNumber(resp.StatusCode()))
	tbl.RawSetString("body", lua.LString(resp.Body()))
	tbl.RawSetString("is_ok", lua.LBool(resp.IsSuccessful()))
	tbl.RawSetString("is_error", lua.LBool(resp.IsFailed()))
	tbl.RawSetString("is_server_error", lua.LBool(resp.IsServerError()))
	tbl.RawSetString("is_client_error", lua.LBool(resp.IsClientError()))

	hdr := ls.NewTable()
	for k, v := range resp.Headers() {
		hdr.RawSetString(strings.ToLower(k), lua.LString(v))
	}
	tbl.RawSetString("headers", hdr)

	mt := ls.NewTable()
	mt.RawSetString("json", ls.NewFunction(func(ls *lua.LState) int {
		var data any
		if err := resp.JSON(&data); err != nil {
			ls.RaiseError("Http response.json(): %v", err)
			return 0
		}
		ls.Push(goValueToLua(ls, data))
		return 1
	}))

	mt.RawSetString("__tostring", ls.NewFunction(func(ls *lua.LState) int {
		ls.Push(lua.LString(fmt.Sprintf("HttpResponse %d (%d bytes)", resp.StatusCode(), len(resp.Body()))))
		return 1
	}))

	ls.SetMetatable(tbl, mt)
	return tbl
}
