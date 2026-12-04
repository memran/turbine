package lua

import (
	"context"
	"database/sql"
	"encoding/json"
	"net"
	"net/http"
	"strconv"

	"github.com/memran/turbine/turbine/auth"
	lua "github.com/yuin/gopher-lua"
)

type requestCtxKey struct{}
type stateTxKey struct{}

type requestState struct {
	r            *http.Request
	params       map[string]string
	body         bodyCache
	session      *auth.Session
	sessionToken string
	sessionDirty bool
}

// setStateTx records the transaction opened by db.begin()/db:transaction so
// every db.* call inside the callback uses it, and so an uncommitted
// transaction is rolled back when the state returns to the pool.
func setStateTx(ls *lua.LState, tx *sql.Tx) {
	ctx := ls.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	ls.SetContext(context.WithValue(ctx, stateTxKey{}, tx))
}

func getStateTx(ls *lua.LState) *sql.Tx {
	if ctx := ls.Context(); ctx != nil {
		if tx, ok := ctx.Value(stateTxKey{}).(*sql.Tx); ok {
			return tx
		}
	}
	return nil
}

func clearStateTx(ls *lua.LState, tx *sql.Tx) {
	if getStateTx(ls) != tx {
		return
	}
	if ctx := ls.Context(); ctx != nil {
		ls.SetContext(context.WithValue(ctx, stateTxKey{}, (*sql.Tx)(nil)))
	}
}

type bodyCache struct {
	raw    string
	json   map[string]any
	parsed bool
}

func initRequestState(ls *lua.LState) {
	ctx := ls.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	if _, ok := ctx.Value(requestCtxKey{}).(*requestState); !ok {
		ctx = context.WithValue(ctx, requestCtxKey{}, &requestState{})
		ls.SetContext(ctx)
	}
}

func storeRequestData(ls *lua.LState, r *http.Request, body string, params map[string]string) {
	initRequestState(ls)
	rs := getRequestState(ls)
	rs.r = r
	rs.params = params
	rs.body.raw = body
	rs.body.parsed = false
	rs.body.json = nil
	// Never let a pooled state carry a previous request's session into this one.
	rs.session = nil
	rs.sessionToken = ""
	rs.sessionDirty = false
}

func getRequestState(ls *lua.LState) *requestState {
	ctx := ls.Context()
	if ctx == nil {
		return nil
	}
	rs, _ := ctx.Value(requestCtxKey{}).(*requestState)
	return rs
}

func getRequest(ls *lua.LState) *http.Request {
	rs := getRequestState(ls)
	if rs == nil {
		return nil
	}
	return rs.r
}

func getChiParams(ls *lua.LState) map[string]string {
	rs := getRequestState(ls)
	if rs == nil {
		return nil
	}
	return rs.params
}

func getBodyCache(ls *lua.LState) *bodyCache {
	rs := getRequestState(ls)
	if rs == nil {
		return nil
	}
	return &rs.body
}

func parseJSONBody(ls *lua.LState) map[string]any {
	bc := getBodyCache(ls)
	if bc == nil {
		return nil
	}
	if !bc.parsed {
		var result map[string]any
		if err := json.Unmarshal([]byte(bc.raw), &result); err != nil {
			bc.json = map[string]any{}
		} else {
			bc.json = result
		}
		bc.parsed = true
	}
	return bc.json
}

func storeSession(ls *lua.LState, token string, session *auth.Session) {
	rs := getRequestState(ls)
	if rs != nil {
		rs.session = session
		rs.sessionToken = token
		rs.sessionDirty = false
	}
}

func getSession(ls *lua.LState) (*auth.Session, string) {
	rs := getRequestState(ls)
	if rs == nil {
		return nil, ""
	}
	return rs.session, rs.sessionToken
}

func sessionDirty(ls *lua.LState) bool {
	rs := getRequestState(ls)
	if rs == nil {
		return false
	}
	return rs.sessionDirty
}

func markSessionDirty(ls *lua.LState) {
	rs := getRequestState(ls)
	if rs != nil {
		rs.sessionDirty = true
	}
}

func clearSession(ls *lua.LState) {
	rs := getRequestState(ls)
	if rs != nil {
		rs.session = nil
		rs.sessionToken = ""
		rs.sessionDirty = true
	}
}

func buildRequestProtos(ls *lua.LState) {
	ls.SetGlobal("_ReqMt", buildRequestMetatable(ls))
	ls.SetGlobal("_HdrMt", buildSubProxyMetatable(ls, subProxyHeaders))
	ls.SetGlobal("_QryMt", buildSubProxyMetatable(ls, subProxyQuery))
	ls.SetGlobal("_PrmMt", buildSubProxyMetatable(ls, subProxyParams))
}

func buildRequestMetatable(ls *lua.LState) *lua.LTable {
	mt := ls.NewTable()

	mt.RawSetString("__index", ls.NewFunction(func(innerLs *lua.LState) int {
		tbl := innerLs.CheckTable(1)
		key := innerLs.CheckString(2)

		r := getRequest(innerLs)
		if r == nil {
			innerLs.Push(lua.LNil)
			return 1
		}

		switch key {
		case "method":
			innerLs.Push(lua.LString(r.Method))
		case "path":
			innerLs.Push(lua.LString(r.URL.Path))
		case "body":
			body := ""
			if bc := getBodyCache(innerLs); bc != nil {
				body = bc.raw
			}
			innerLs.Push(lua.LString(body))
		case "ip":
			host, _, err := net.SplitHostPort(r.RemoteAddr)
			if err != nil {
				innerLs.Push(lua.LString(r.RemoteAddr))
			} else {
				innerLs.Push(lua.LString(host))
			}
		case "headers":
			proxy := newSubProxyTable(innerLs, innerLs.GetGlobal("_HdrMt").(*lua.LTable))
			tbl.RawSetString("headers", proxy)
			innerLs.Push(proxy)
		case "query_string":
			innerLs.Push(lua.LString(r.URL.RawQuery))
		case "params":
			proxy := newSubProxyTable(innerLs, innerLs.GetGlobal("_PrmMt").(*lua.LTable))
			tbl.RawSetString("params", proxy)
			innerLs.Push(proxy)
		case "input", "param", "json", "all", "number", "query":
			innerLs.Push(mt.RawGetString(key))
		default:
			innerLs.Push(lua.LNil)
		}
		return 1
	}))

	mt.RawSetString("input", ls.NewFunction(requestInputMethod))
	mt.RawSetString("param", ls.NewFunction(requestParamMethod))
	mt.RawSetString("number", ls.NewFunction(requestNumberMethod))
	mt.RawSetString("json", ls.NewFunction(requestJSONMethod))
	mt.RawSetString("all", ls.NewFunction(requestAllMethod))
	mt.RawSetString("query", ls.NewFunction(requestQueryMethod))

	return mt
}

type subProxyType int

const (
	subProxyHeaders subProxyType = iota
	subProxyQuery
	subProxyParams
)

func buildSubProxyMetatable(ls *lua.LState, typ subProxyType) *lua.LTable {
	mt := ls.NewTable()
	mt.RawSetString("__index", ls.NewFunction(func(innerLs *lua.LState) int {
		key := innerLs.CheckString(2)
		innerLs.Push(subProxyLookup(innerLs, key, typ))
		return 1
	}))
	return mt
}

func newSubProxyTable(ls *lua.LState, mt *lua.LTable) *lua.LTable {
	tbl := ls.NewTable()
	tbl.Metatable = mt
	return tbl
}

func subProxyLookup(ls *lua.LState, key string, typ subProxyType) lua.LValue {
	switch typ {
	case subProxyHeaders:
		r := getRequest(ls)
		if r == nil {
			return lua.LNil
		}
		return lua.LString(r.Header.Get(key))
	case subProxyQuery:
		r := getRequest(ls)
		if r == nil {
			return lua.LNil
		}
		return lua.LString(r.URL.Query().Get(key))
	case subProxyParams:
		params := getChiParams(ls)
		if params != nil {
			if v, ok := params[key]; ok {
				return lua.LString(v)
			}
		}
		return lua.LNil
	}
	return lua.LNil
}

func requestInputMethod(innerLs *lua.LState) int {
	key := innerLs.CheckString(2)
	defaultVal := ""
	if innerLs.GetTop() >= 3 {
		defaultVal = innerLs.CheckString(3)
	}

	r := getRequest(innerLs)
	if r == nil {
		innerLs.Push(lua.LString(defaultVal))
		return 1
	}

	if params := getChiParams(innerLs); params != nil {
		if v, ok := params[key]; ok {
			innerLs.Push(lua.LString(v))
			return 1
		}
	}

	if v := r.URL.Query().Get(key); v != "" {
		innerLs.Push(lua.LString(v))
		return 1
	}

	if v := r.PostFormValue(key); v != "" {
		innerLs.Push(lua.LString(v))
		return 1
	}

	js := parseJSONBody(innerLs)
	if js != nil {
		if v, ok := js[key]; ok {
			innerLs.Push(goValueToLua(innerLs, v))
			return 1
		}
	}

	innerLs.Push(lua.LString(defaultVal))
	return 1
}

func requestParamMethod(innerLs *lua.LState) int {
	key := innerLs.CheckString(2)
	defaultVal := ""
	if innerLs.GetTop() >= 3 {
		defaultVal = innerLs.CheckString(3)
	}

	if params := getChiParams(innerLs); params != nil {
		if v, ok := params[key]; ok {
			innerLs.Push(lua.LString(v))
			return 1
		}
	}

	innerLs.Push(lua.LString(defaultVal))
	return 1
}

func requestNumberMethod(innerLs *lua.LState) int {
	key := innerLs.CheckString(2)
	var defaultVal float64
	if innerLs.GetTop() >= 3 {
		defaultVal = float64(innerLs.CheckNumber(3))
	}

	if params := getChiParams(innerLs); params != nil {
		if v, ok := params[key]; ok {
			if n, err := strconv.ParseFloat(v, 64); err == nil {
				innerLs.Push(lua.LNumber(n))
				return 1
			}
		}
	}

	r := getRequest(innerLs)
	if r != nil {
		if v := r.URL.Query().Get(key); v != "" {
			if n, err := strconv.ParseFloat(v, 64); err == nil {
				innerLs.Push(lua.LNumber(n))
				return 1
			}
		}
	}

	js := parseJSONBody(innerLs)
	if js != nil {
		if v, ok := js[key]; ok {
			switch n := v.(type) {
			case float64:
				innerLs.Push(lua.LNumber(n))
				return 1
			}
		}
	}

	innerLs.Push(lua.LNumber(defaultVal))
	return 1
}

func requestJSONMethod(innerLs *lua.LState) int {
	js := parseJSONBody(innerLs)
	if js == nil {
		innerLs.Push(lua.LNil)
		return 1
	}

	if innerLs.GetTop() >= 2 {
		key := innerLs.CheckString(2)
		if v, ok := js[key]; ok {
			innerLs.Push(goValueToLua(innerLs, v))
		} else {
			defaultVal := ""
			if innerLs.GetTop() >= 3 {
				defaultVal = innerLs.CheckString(3)
			}
			innerLs.Push(lua.LString(defaultVal))
		}
		return 1
	}

	innerLs.Push(goValueToLua(innerLs, js))
	return 1
}

func requestAllMethod(innerLs *lua.LState) int {
	if innerLs.GetTop() >= 2 {
		key := innerLs.CheckString(2)
		defaultVal := ""
		if innerLs.GetTop() >= 3 {
			defaultVal = innerLs.CheckString(3)
		}

		r := getRequest(innerLs)
		if r == nil {
			innerLs.Push(lua.LString(defaultVal))
			return 1
		}

		if params := getChiParams(innerLs); params != nil {
			if v, ok := params[key]; ok {
				innerLs.Push(lua.LString(v))
				return 1
			}
		}

		js := parseJSONBody(innerLs)
		if js != nil {
			if v, ok := js[key]; ok {
				innerLs.Push(goValueToLua(innerLs, v))
				return 1
			}
		}

		if v := r.URL.Query().Get(key); v != "" {
			innerLs.Push(lua.LString(v))
			return 1
		}

		innerLs.Push(lua.LString(defaultVal))
		return 1
	}

	all := innerLs.NewTable()
	r := getRequest(innerLs)
	if r == nil {
		innerLs.Push(all)
		return 1
	}

	js := parseJSONBody(innerLs)
	if js != nil {
		for k, v := range js {
			all.RawSetString(k, goValueToLua(innerLs, v))
		}
	}

	for k, v := range r.URL.Query() {
		if all.RawGetString(k) == lua.LNil {
			if len(v) > 0 {
				all.RawSetString(k, lua.LString(v[0]))
			}
		}
	}

	if params := getChiParams(innerLs); params != nil {
		for k, v := range params {
			if all.RawGetString(k) == lua.LNil {
				all.RawSetString(k, lua.LString(v))
			}
		}
	}

	innerLs.Push(all)
	return 1
}

func requestQueryMethod(innerLs *lua.LState) int {
	key := innerLs.CheckString(2)
	defaultVal := ""
	if innerLs.GetTop() >= 3 {
		defaultVal = innerLs.CheckString(3)
	}
	r := getRequest(innerLs)
	if r == nil {
		innerLs.Push(lua.LString(defaultVal))
		return 1
	}
	if v := r.URL.Query().Get(key); v != "" {
		innerLs.Push(lua.LString(v))
		return 1
	}
	innerLs.Push(lua.LString(defaultVal))
	return 1
}

func newLazyRequest(ls *lua.LState) *lua.LTable {
	mt := ls.GetGlobal("_ReqMt")
	if mt == lua.LNil {
		buildRequestProtos(ls)
		mt = ls.GetGlobal("_ReqMt")
	}
	mtTbl := mt.(*lua.LTable)

	req := ls.GetGlobal("Request")
	if req != lua.LNil && req.Type() == lua.LTTable {
		res := req.(*lua.LTable)
		res.Metatable = mtTbl
		return res
	}
	return newSubProxyTable(ls, mtTbl)
}
