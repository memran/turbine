package lua

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/memran/go-consolekit/console"
	"github.com/memran/turbine/turbine/ai"
	"github.com/memran/turbine/turbine/auth"
	"github.com/memran/turbine/turbine/cache"
	"github.com/memran/turbine/turbine/database"
	"github.com/memran/turbine/turbine/email"
	"github.com/memran/turbine/turbine/events"
	"github.com/memran/turbine/turbine/template"
	lua "github.com/yuin/gopher-lua"
	"golang.org/x/crypto/bcrypt"
)

// sqlPlaceholders returns n bind placeholders for the engine's driver.
func sqlPlaceholders(db *database.Engine, n int) []string {
	out := make([]string, n)
	for i := range out {
		if db.Driver() == "postgres" {
			out[i] = fmt.Sprintf("$%d", i+1)
		} else {
			out[i] = "?"
		}
	}
	return out
}

// dummyPasswordHash is compared against when the account does not exist so the
// response time does not reveal whether an email is registered.
var dummyPasswordHash = sync.OnceValue(func() []byte {
	h, _ := bcrypt.GenerateFromPassword([]byte("turbine-dummy-password"), bcrypt.DefaultCost)
	return h
})

// loadUserRoles fetches role slugs for a user, defaulting to "user".
func loadUserRoles(deps GlobalDeps, userID string) []string {
	if deps.DB == nil {
		return []string{"user"}
	}
	rows, err := deps.DB.Query(
		"SELECT r.slug FROM roles r JOIN role_user ru ON ru.role_id = r.id WHERE ru.user_id = "+sqlPlaceholders(deps.DB, 1)[0],
		userID,
	)
	var roles []string
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var slug string
			if err := rows.Scan(&slug); err == nil {
				roles = append(roles, slug)
			}
		}
	}
	if len(roles) == 0 {
		roles = []string{"user"}
	}
	return roles
}

// revokeCurrentSession invalidates the pre-login token to prevent session
// fixation when the driver stores sessions server-side.
func revokeCurrentSession(ls *lua.LState, mgr *auth.Manager) {
	if mgr == nil {
		return
	}
	if _, token := getSession(ls); token != "" {
		_ = mgr.RevokeSession(token)
	}
}

var (
	luaCode200    = lua.LNumber(200)
	luaCode204    = lua.LNumber(204)
	luaCode302    = lua.LNumber(302)
	luaCode500    = lua.LNumber(500)
	luaAppJSON    = lua.LString("application/json")
	luaTextHTML   = lua.LString("text/html")
	luaTextPlain  = lua.LString("text/plain")
	luaCTLocation = lua.LString("Location")
	luaCTType     = lua.LString("Content-Type")
)

type LuaResponse struct {
	Status  int
	Headers map[string]string
	Body    string
	Cookies []*http.Cookie
}

func setStaticGlobals(ls *lua.LState, deps GlobalDeps) {
	ls.SetGlobal("Route", buildRouteGlobal(ls, deps.RouteRegistrar))
	ls.SetGlobal("Json", buildJSONGlobal(ls))
	ls.SetGlobal("Log", buildLogGlobal(ls, deps.Logger))
	ls.SetGlobal("Config", buildConfigGlobal(ls, deps.ConfigData))
	ls.SetGlobal("DB", buildDBPlaceholder(ls))
	ls.SetGlobal("Session", buildSessionGlobal(ls, deps.SessionHandler))
	ls.SetGlobal("Auth", buildAuthGlobal(ls, deps))
	ls.SetGlobal("Queue", buildQueueGlobal(ls, deps.QueueProvider))
	ls.SetGlobal("Event", buildEventGlobal(ls, deps.EventDispatcher))
	ls.SetGlobal("Ai", buildAIGlobal(ls, deps.AI))
	ls.SetGlobal("Cache", buildCacheGlobal(ls, deps.Cache))
	ls.SetGlobal("Mail", buildMailGlobal(ls, deps.Mail))
	if deps.ViewDir != "" || deps.Renderer != nil {
		ls.SetGlobal("View", buildViewGlobal(ls, deps))
	} else {
		ls.SetGlobal("View", ls.NewTable())
	}
	ls.SetGlobal("_ResponseProto", buildResponseGlobal(ls))
	buildRequestProtos(ls)
	ls.SetGlobal("Command", buildCommandGlobal(ls))
	ls.SetGlobal("Console", buildConsoleGlobal(ls))
	ls.SetGlobal("Http", buildHTTPGlobal(ls, deps.HTTPTimeout, deps.HTTPMaxResponseBytes))
	ls.SetGlobal("Crypto", buildCryptoGlobal(ls))
}

func setRequestGlobals(ls *lua.LState) {
	req := newLazyRequest(ls)
	ls.SetGlobal("Request", req)

	protoResp := ls.GetGlobal("_ResponseProto")
	if protoResp != lua.LNil {
		resp := protoResp.(*lua.LTable)
		resp.RawSetString("_status", luaCode200)
		resp.RawSetString("_headers", lua.LNil)
		resp.RawSetString("_payload", lua.LNil)
		resp.RawSetString("_cookies", lua.LNil)
		ls.SetGlobal("Response", resp)
	} else {
		resp := buildResponseGlobal(ls)
		ls.SetGlobal("Response", resp)
		ls.SetGlobal("_ResponseProto", resp)
	}
}

type GlobalDeps struct {
	RouteRegistrar       RouteRegistrar
	Logger               *slog.Logger
	ConfigData           map[string]any
	ViewDir              string
	Renderer             template.Renderer
	SessionHandler       *SessionHandler
	QueueProvider        QueueProvider
	EventDispatcher      *events.Dispatcher
	AI                   *ai.Gateway
	Cache                cache.Cache
	Mail                 *email.Client
	Auth                 *auth.Manager
	DB                   *database.Engine
	HTTPTimeout          time.Duration
	HTTPMaxResponseBytes int64
}

func routeStart(ls *lua.LState) int {
	if ls.Get(1).Type() == lua.LTTable {
		return 2
	}
	return 1
}

func buildRouteGlobal(ls *lua.LState, registrar RouteRegistrar) *lua.LTable {
	tbl := ls.NewTable()

	registerMethod := func(method string) func(*lua.LState) int {
		return func(ls *lua.LState) int {
			start := routeStart(ls)
			pattern := ls.CheckString(start)
			arg2 := ls.Get(start + 1)
			middleware := extractMiddlewareArgs(ls, start+2)
			if registrar != nil {
				if arg2.Type() == lua.LTFunction {
					fn := arg2.(*lua.LFunction)
					registrar.AddInlineLuaRoute(method, pattern, fn.Proto, middleware...)
				} else {
					target := ls.CheckString(start + 1)
					registrar.AddLuaRoute(method, pattern, target, middleware...)
				}
			}
			return 0
		}
	}

	tbl.RawSetString("get", ls.NewFunction(registerMethod("GET")))
	tbl.RawSetString("post", ls.NewFunction(registerMethod("POST")))
	tbl.RawSetString("put", ls.NewFunction(registerMethod("PUT")))
	tbl.RawSetString("patch", ls.NewFunction(registerMethod("PATCH")))
	tbl.RawSetString("delete", ls.NewFunction(registerMethod("DELETE")))

	tbl.RawSetString("resource", ls.NewFunction(func(ls *lua.LState) int {
		start := routeStart(ls)
		base := ls.CheckString(start)
		ctrl := ls.CheckString(start + 1)
		middleware := extractMiddlewareArgs(ls, start+2)

		routes := []struct{ method, pattern, action string }{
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
			if registrar != nil {
				registrar.AddLuaRoute(rt.method, rt.pattern, rt.action, middleware...)
			}
		}
		return 0
	}))

	tbl.RawSetString("group", ls.NewFunction(func(ls *lua.LState) int {
		fn := ls.CheckFunction(ls.GetTop())
		middleware := extractMiddlewareArgs(ls, 1)

		subRegistrar := newGroupRegistrar(registrar, middleware)
		subTbl := buildRouteGlobal(ls, subRegistrar)
		ls.Push(fn)
		ls.Push(subTbl)
		ls.Call(1, 0)
		return 0
	}))

	return tbl
}

func buildResponseGlobal(ls *lua.LState) *lua.LTable {
	resp := ls.NewTable()

	resp.RawSetString("_status", luaCode200)
	resp.RawSetString("_headers", lua.LNil)
	resp.RawSetString("_payload", lua.LNil)
	resp.RawSetString("_cookies", lua.LNil)

	metatable := ls.NewTable()

	metatable.RawSetString("status", ls.NewFunction(func(ls *lua.LState) int {
		// Support both Response:status(code) (colon) and
		// Response.status(code) (dot) call styles.
		var self *lua.LTable
		idx := 1
		if t, ok := ls.Get(1).(*lua.LTable); ok {
			self = t
			idx = 2
		} else if t, ok := ls.GetGlobal("Response").(*lua.LTable); ok {
			self = t
		}
		if self == nil {
			ls.RaiseError("Response:status() called without a response object")
			return 0
		}
		code := ls.CheckInt(idx)
		self.RawSetString("_status", lua.LNumber(code))
		ls.Push(self)
		return 1
	}))

	metatable.RawSetString("json", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		data := ls.Get(2)
		setResponseHeader(ls, self, "Content-Type", "application/json")
		self.RawSetString("_payload", data)
		ls.Push(self)
		return 1
	}))

	metatable.RawSetString("html", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		html := ls.CheckString(2)
		setResponseHeader(ls, self, "Content-Type", "text/html")
		self.RawSetString("_payload", lua.LString(html))
		ls.Push(self)
		return 1
	}))

	metatable.RawSetString("text", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		txt := ls.CheckString(2)
		setResponseHeader(ls, self, "Content-Type", "text/plain")
		self.RawSetString("_payload", lua.LString(txt))
		ls.Push(self)
		return 1
	}))

	metatable.RawSetString("redirect", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		url := ls.CheckString(2)
		code := 302
		if ls.GetTop() >= 3 {
			code = ls.CheckInt(3)
		}
		setResponseHeader(ls, self, "Location", url)
		self.RawSetString("_status", lua.LNumber(code))
		ls.Push(self)
		return 1
	}))

	metatable.RawSetString("no_content", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		self.RawSetString("_status", lua.LNumber(204))
		ls.Push(self)
		return 1
	}))

	metatable.RawSetString("set_cookie", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		name := ls.CheckString(2)
		value := ls.CheckString(3)
		opts := lua.LNil
		if ls.GetTop() >= 4 {
			opts = ls.Get(4)
		}

		cookie := ls.NewTable()
		cookie.RawSetString("name", lua.LString(name))
		cookie.RawSetString("value", lua.LString(value))
		if opts != lua.LNil && opts.Type() == lua.LTTable {
			optsTbl := opts.(*lua.LTable)
			if v := optsTbl.RawGetString("max_age"); v != lua.LNil {
				cookie.RawSetString("max_age", v)
			}
			if v := optsTbl.RawGetString("path"); v != lua.LNil {
				cookie.RawSetString("path", lua.LString(lvToStringStatic(v)))
			}
			if v := optsTbl.RawGetString("domain"); v != lua.LNil {
				cookie.RawSetString("domain", lua.LString(lvToStringStatic(v)))
			}
			if v := optsTbl.RawGetString("http_only"); v != lua.LNil {
				cookie.RawSetString("http_only", lua.LBool(luaValueToGo(v).(bool)))
			}
			if v := optsTbl.RawGetString("secure"); v != lua.LNil {
				cookie.RawSetString("secure", lua.LBool(luaValueToGo(v).(bool)))
			}
			if v := optsTbl.RawGetString("same_site"); v != lua.LNil {
				cookie.RawSetString("same_site", v)
			}
		}

		cookies := self.RawGetString("_cookies")
		if cookies == lua.LNil {
			cookies = ls.NewTable()
			self.RawSetString("_cookies", cookies)
		}
		cookiesTbl := cookies.(*lua.LTable)
		cookiesTbl.Append(cookie)
		ls.Push(self)
		return 1
	}))

	metatable.RawSetString("__index", metatable)
	ls.SetMetatable(resp, metatable)

	return resp
}

// buildCryptoGlobal exposes cryptographically secure randomness to Lua.
// math.random is seedable/predictable and must not be used for tokens.
func buildCryptoGlobal(ls *lua.LState) *lua.LTable {
	tbl := ls.NewTable()

	tbl.RawSetString("random_hex", ls.NewFunction(func(ls *lua.LState) int {
		n := 16
		if ls.GetTop() >= 1 && ls.Get(1).Type() == lua.LTNumber {
			n = int(ls.CheckNumber(1))
		}
		if n <= 0 {
			n = 16
		}
		if n > 64 {
			n = 64
		}
		buf := make([]byte, n)
		if _, err := rand.Read(buf); err != nil {
			ls.RaiseError("Crypto.random_hex(): %v", err)
			return 0
		}
		ls.Push(lua.LString(hex.EncodeToString(buf)))
		return 1
	}))

	return tbl
}

func buildJSONGlobal(ls *lua.LState) *lua.LTable {
	tbl := ls.NewTable()

	tbl.RawSetString("encode", ls.NewFunction(func(ls *lua.LState) int {
		val := ls.Get(1)
		goVal := luaValueToGo(val)
		js, err := json.Marshal(goVal)
		if err != nil {
			ls.RaiseError("Json.encode(): %v", err)
			return 0
		}
		ls.Push(lua.LString(string(js)))
		return 1
	}))

	tbl.RawSetString("decode", ls.NewFunction(func(ls *lua.LState) int {
		str := ls.CheckString(1)
		var result any
		if err := json.Unmarshal([]byte(str), &result); err != nil {
			ls.RaiseError("Json.decode(): %v", err)
			return 0
		}
		ls.Push(goValueToLua(ls, result))
		return 1
	}))

	return tbl
}

func buildLogGlobal(ls *lua.LState, logger *slog.Logger) *lua.LTable {
	tbl := ls.NewTable()

	loggers := map[string]func(string, ...any){
		"debug": func(msg string, args ...any) {
			if logger != nil {
				logger.Debug(msg, args...)
			}
		},
		"info": func(msg string, args ...any) {
			if logger != nil {
				logger.Info(msg, args...)
			}
		},
		"warn": func(msg string, args ...any) {
			if logger != nil {
				logger.Warn(msg, args...)
			}
		},
		"error": func(msg string, args ...any) {
			if logger != nil {
				logger.Error(msg, args...)
			}
		},
	}

	for level, fn := range loggers {
		level := level
		fn := fn
		tbl.RawSetString(level, ls.NewFunction(func(ls *lua.LState) int {
			msg := ls.CheckString(1)
			var attrs []any
			if ls.GetTop() >= 2 {
				if tbl, ok := ls.Get(2).(*lua.LTable); ok {
					tbl.ForEach(func(k, v lua.LValue) {
						attrs = append(attrs, lvToStringStatic(k), luaValueToGo(v))
					})
				}
			}
			fn(msg, attrs...)
			return 0
		}))
	}

	return tbl
}

func buildConfigGlobal(ls *lua.LState, data map[string]any) *lua.LTable {
	if data == nil {
		return ls.NewTable()
	}
	return goValueToLua(ls, data).(*lua.LTable)
}

func buildViewGlobal(ls *lua.LState, deps GlobalDeps) *lua.LTable {
	tbl := ls.NewTable()

	tbl.RawSetString("render", ls.NewFunction(func(ls *lua.LState) int {
		name := ls.CheckString(2)
		if !safeTemplateName(name) {
			ls.RaiseError("View.render: invalid template path %q", name)
			return 0
		}
		var data map[string]any
		if ls.GetTop() >= 3 {
			if t, ok := ls.Get(3).(*lua.LTable); ok {
				data = luaTableToGoMap(t)
			}
		}
		if data == nil {
			data = make(map[string]any)
		}
		session, _ := getSession(ls)
		if session != nil {
			token := ""
			if session.Metadata != nil {
				if v, ok := session.Metadata["csrf_token"]; ok {
					token, _ = v.(string)
				}
			}
			data["csrf_token"] = token
		}

		if deps.Renderer != nil {
			rendered, err := deps.Renderer.RenderString(name, data)
			if err != nil {
				ls.RaiseError("View.render(%s): %v", name, err)
				return 0
			}
			resp := ls.GetGlobal("Response")
			if resp != lua.LNil && resp.Type() == lua.LTTable {
				setResponseHeader(ls, resp.(*lua.LTable), "Content-Type", "text/html")
			}
			ls.Push(lua.LString(rendered))
			return 1
		}

		templatePath := deps.ViewDir + "/" + name
		content, err := console.File(templatePath).Read()
		if err != nil {
			ls.RaiseError("View.render(%s): %v", name, err)
			return 0
		}
		rendered := renderTemplateSimple(content, data)
		resp := ls.GetGlobal("Response")
		if resp != lua.LNil && resp.Type() == lua.LTTable {
			setResponseHeader(ls, resp.(*lua.LTable), "Content-Type", "text/html")
		}
		ls.Push(lua.LString(rendered))
		return 1
	}))

	return tbl
}

// safeTemplateName rejects absolute paths and parent traversal so a template
// name derived from user input cannot read arbitrary files.
func safeTemplateName(name string) bool {
	if name == "" || filepath.IsAbs(name) || strings.Contains(name, "..") {
		return false
	}
	clean := filepath.ToSlash(filepath.Clean(name))
	return clean == filepath.ToSlash(name) && !strings.HasPrefix(clean, "/")
}

func renderTemplateSimple(tmpl string, data map[string]any) string {
	result := tmpl
	for key, val := range data {
		// Values are HTML-escaped: the fallback renderer must not introduce XSS
		// when the Pongo2 engine is unavailable.
		s := html.EscapeString(fmt.Sprintf("%v", val))
		placeholder := "{{ " + key + " }}"
		result = console.NewStr(result).Replace(placeholder, s).String()
		result = console.NewStr(result).Replace("{{"+key+"}}", s).String()
	}
	return result
}

func buildDBPlaceholder(ls *lua.LState) *lua.LTable {
	tbl := ls.NewTable()
	tbl.RawSetString("ready", lua.LBool(false))
	tbl.RawSetString("driver", lua.LString(""))
	return tbl
}

func buildSessionGlobal(ls *lua.LState, handler *SessionHandler) *lua.LTable {
	tbl := ls.NewTable()

	// Session methods accept both Session.set(k, v) and Session:set(k, v):
	// detect the implicit self argument so examples written in either style work.
	offset := func(ls *lua.LState) int {
		if _, ok := ls.Get(1).(*lua.LTable); ok {
			return 1
		}
		return 0
	}

	tbl.RawSetString("get", ls.NewFunction(func(ls *lua.LState) int {
		off := offset(ls)
		key := ls.CheckString(1 + off)
		var defaultVal lua.LValue = lua.LNil
		if ls.GetTop() >= 2+off {
			defaultVal = ls.Get(2 + off)
		}
		session, _ := getSession(ls)
		if session == nil || session.Metadata == nil {
			ls.Push(defaultVal)
			return 1
		}
		if v, ok := session.Metadata[key]; ok {
			ls.Push(goValueToLua(ls, v))
		} else {
			ls.Push(defaultVal)
		}
		return 1
	}))

	tbl.RawSetString("set", ls.NewFunction(func(ls *lua.LState) int {
		off := offset(ls)
		key := ls.CheckString(1 + off)
		val := ls.Get(2 + off)
		session, _ := getSession(ls)
		if session == nil {
			return 0
		}
		if session.Metadata == nil {
			session.Metadata = make(map[string]any)
		}
		session.Metadata[key] = luaValueToGo(val)
		markSessionDirty(ls)
		return 0
	}))

	remove := ls.NewFunction(func(ls *lua.LState) int {
		key := ls.CheckString(1 + offset(ls))
		session, _ := getSession(ls)
		if session != nil && session.Metadata != nil {
			delete(session.Metadata, key)
			markSessionDirty(ls)
		}
		return 0
	})
	tbl.RawSetString("remove", remove)
	tbl.RawSetString("forget", remove)

	tbl.RawSetString("clear", ls.NewFunction(func(ls *lua.LState) int {
		session, _ := getSession(ls)
		if session != nil {
			session.Metadata = make(map[string]any)
			markSessionDirty(ls)
		}
		return 0
	}))

	tbl.RawSetString("token", ls.NewFunction(func(ls *lua.LState) int {
		_, token := getSession(ls)
		ls.Push(lua.LString(token))
		return 1
	}))

	tbl.RawSetString("exists", ls.NewFunction(func(ls *lua.LState) int {
		session, _ := getSession(ls)
		ls.Push(lua.LBool(session != nil))
		return 1
	}))

	tbl.RawSetString("user", ls.NewFunction(func(ls *lua.LState) int {
		session, _ := getSession(ls)
		if session == nil {
			ls.Push(lua.LNil)
			return 1
		}
		utbl := ls.NewTable()
		utbl.RawSetString("id", lua.LString(session.UserID))
		utbl.RawSetString("email", lua.LString(session.Email))
		roles := ls.NewTable()
		for i, r := range session.Roles {
			roles.RawSetInt(i+1, lua.LString(r))
		}
		utbl.RawSetString("roles", roles)
		ls.Push(utbl)
		return 1
	}))

	return tbl
}

func buildAuthGlobal(ls *lua.LState, deps GlobalDeps) *lua.LTable {
	tbl := ls.NewTable()

	tbl.RawSetString("user", ls.NewFunction(func(ls *lua.LState) int {
		session, _ := getSession(ls)
		if session == nil {
			ls.Push(lua.LNil)
			return 1
		}
		utbl := ls.NewTable()
		utbl.RawSetString("id", lua.LString(session.UserID))
		utbl.RawSetString("email", lua.LString(session.Email))
		roles := ls.NewTable()
		for i, r := range session.Roles {
			roles.RawSetInt(i+1, lua.LString(r))
		}
		utbl.RawSetString("roles", roles)
		ls.Push(utbl)
		return 1
	}))

	tbl.RawSetString("check", ls.NewFunction(func(ls *lua.LState) int {
		session, _ := getSession(ls)
		ls.Push(lua.LBool(session != nil))
		return 1
	}))

	tbl.RawSetString("id", ls.NewFunction(func(ls *lua.LState) int {
		session, _ := getSession(ls)
		if session == nil {
			ls.Push(lua.LNil)
		} else {
			ls.Push(lua.LString(session.UserID))
		}
		return 1
	}))

	tbl.RawSetString("logout", ls.NewFunction(func(ls *lua.LState) int {
		session, token := getSession(ls)
		if session == nil || deps.Auth == nil {
			return 0
		}
		_ = deps.Auth.RevokeSession(token)
		clearSession(ls)
		markSessionDirty(ls)
		return 0
	}))

	tbl.RawSetString("register", ls.NewFunction(func(ls *lua.LState) int {
		name := ls.CheckString(1)
		email := ls.CheckString(2)
		password := ls.CheckString(3)
		if deps.DB == nil {
			ls.Push(lua.LBool(false))
			ls.Push(lua.LString("Database not available"))
			return 2
		}
		var count int
		err := deps.DB.QueryRow("SELECT COUNT(*) FROM users WHERE email = "+sqlPlaceholders(deps.DB, 1)[0], email).Scan(&count)
		if err == nil && count > 0 {
			ls.Push(lua.LBool(false))
			ls.Push(lua.LString("Email already registered"))
			return 2
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			ls.Push(lua.LBool(false))
			ls.Push(lua.LString("Failed to hash password"))
			return 2
		}
		ph := sqlPlaceholders(deps.DB, 3)
		res, err := deps.DB.Exec(
			fmt.Sprintf("INSERT INTO users (name, email, password) VALUES (%s, %s, %s)", ph[0], ph[1], ph[2]),
			name, email, string(hash))
		if err != nil {
			ls.Push(lua.LBool(false))
			ls.Push(lua.LString("Registration failed"))
			return 2
		}
		userID, _ := res.LastInsertId()
		if userID > 0 {
			deps.DB.Exec("INSERT INTO role_user (user_id, role_id) SELECT "+sqlPlaceholders(deps.DB, 1)[0]+", id FROM roles WHERE slug = 'user'", userID)
		}
		ls.Push(lua.LBool(true))
		ls.Push(lua.LNil)
		return 2
	}))

	tbl.RawSetString("hashPassword", ls.NewFunction(func(ls *lua.LState) int {
		password := ls.CheckString(1)
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			ls.Push(lua.LNil)
			ls.Push(lua.LString("Failed to hash password"))
			return 2
		}
		ls.Push(lua.LString(string(hash)))
		ls.Push(lua.LNil)
		return 2
	}))

	tbl.RawSetString("attempt", ls.NewFunction(func(ls *lua.LState) int {
		email := ls.CheckString(1)
		password := ls.CheckString(2)
		if deps.Auth == nil || deps.DB == nil {
			ls.Push(lua.LBool(false))
			return 1
		}
		var userID, userEmail, hashedPw string
		var active int
		err := deps.DB.QueryRow("SELECT id, email, password, COALESCE(active, 1) FROM users WHERE email = "+sqlPlaceholders(deps.DB, 1)[0], email).
			Scan(&userID, &userEmail, &hashedPw, &active)
		if err != nil {
			_ = bcrypt.CompareHashAndPassword(dummyPasswordHash(), []byte(password))
			ls.Push(lua.LBool(false))
			return 1
		}
		if active == 0 {
			ls.Push(lua.LBool(false))
			return 1
		}
		if err := bcrypt.CompareHashAndPassword([]byte(hashedPw), []byte(password)); err != nil {
			ls.Push(lua.LBool(false))
			return 1
		}
		roles := loadUserRoles(deps, userID)
		revokeCurrentSession(ls, deps.Auth)
		session, token, err := deps.Auth.CreateSession(userID, userEmail, roles)
		if err != nil {
			ls.Push(lua.LBool(false))
			return 1
		}
		storeSession(ls, token, session)
		markSessionDirty(ls)
		ls.Push(lua.LBool(true))
		return 1
	}))

	tbl.RawSetString("login", ls.NewFunction(func(ls *lua.LState) int {
		email := ls.CheckString(1)
		password := ls.CheckString(2)
		if deps.Auth == nil || deps.DB == nil {
			ls.Push(lua.LNil)
			return 1
		}
		var userID, userEmail, hashedPw string
		err := deps.DB.QueryRow("SELECT id, email, password FROM users WHERE email = "+sqlPlaceholders(deps.DB, 1)[0], email).
			Scan(&userID, &userEmail, &hashedPw)
		if err != nil {
			_ = bcrypt.CompareHashAndPassword(dummyPasswordHash(), []byte(password))
			ls.Push(lua.LNil)
			return 1
		}
		if err := bcrypt.CompareHashAndPassword([]byte(hashedPw), []byte(password)); err != nil {
			ls.Push(lua.LNil)
			return 1
		}
		revokeCurrentSession(ls, deps.Auth)
		session, token, err := deps.Auth.CreateSession(userID, userEmail, loadUserRoles(deps, userID))
		if err != nil {
			ls.Push(lua.LNil)
			return 1
		}
		storeSession(ls, token, session)
		markSessionDirty(ls)
		utbl := ls.NewTable()
		utbl.RawSetString("id", lua.LString(session.UserID))
		utbl.RawSetString("email", lua.LString(session.Email))
		ls.Push(utbl)
		return 1
	}))

	tbl.RawSetString("hasRole", ls.NewFunction(func(ls *lua.LState) int {
		slug := ls.CheckString(1)
		session, _ := getSession(ls)
		if session == nil {
			ls.Push(lua.LBool(false))
			return 1
		}
		for _, r := range session.Roles {
			if r == slug {
				ls.Push(lua.LBool(true))
				return 1
			}
		}
		ls.Push(lua.LBool(false))
		return 1
	}))

	return tbl
}

func buildQueueGlobal(ls *lua.LState, qp QueueProvider) *lua.LTable {
	tbl := ls.NewTable()

	tbl.RawSetString("push", ls.NewFunction(func(ls *lua.LState) int {
		jobType := ls.CheckString(1)
		payload := lua.LNil
		if ls.GetTop() >= 2 {
			payload = ls.Get(2)
		}

		def := LookupJob(jobType)
		if def == nil {
			ls.RaiseError("Queue.push(): unknown job type '%s' (no handler registered)", jobType)
			return 0
		}

		data, err := json.Marshal(luaValueToGo(payload))
		if err != nil {
			ls.RaiseError("Queue.push(): %v", err)
			return 0
		}

		if qp != nil {
			if err := qp.Push(def.QueueName, def.Name, data, def.MaxAttempts); err != nil {
				ls.RaiseError("Queue.push(): %v", err)
				return 0
			}
		}

		ls.Push(lua.LBool(true))
		return 1
	}))

	tbl.RawSetString("later", ls.NewFunction(func(ls *lua.LState) int {
		delay := ls.CheckInt(1)
		jobType := ls.CheckString(2)
		payload := lua.LNil
		if ls.GetTop() >= 3 {
			payload = ls.Get(3)
		}

		def := LookupJob(jobType)
		if def == nil {
			ls.RaiseError("Queue.later(): unknown job type '%s' (no handler registered)", jobType)
			return 0
		}

		_ = delay
		if qp != nil {
			data, err := json.Marshal(luaValueToGo(payload))
			if err != nil {
				ls.RaiseError("Queue.later(): %v", err)
				return 0
			}
			if err := qp.Push(def.QueueName, def.Name, data, def.MaxAttempts); err != nil {
				ls.RaiseError("Queue.later(): %v", err)
				return 0
			}
		}

		return 0
	}))

	return tbl
}

func buildEventGlobal(ls *lua.LState, goDispatcher *events.Dispatcher) *lua.LTable {
	tbl := ls.NewTable()

	tbl.RawSetString("fire", ls.NewFunction(func(ls *lua.LState) int {
		eventName := ls.CheckString(1)
		payload := lua.LNil
		if ls.GetTop() >= 2 {
			payload = ls.Get(2)
		}
		if payload.Type() != lua.LTTable {
			payload = ls.NewTable()
		}

		FireEvent(ls, eventName, payload, goDispatcher)
		return 0
	}))

	tbl.RawSetString("listen", ls.NewFunction(func(ls *lua.LState) int {
		eventName := ls.CheckString(1)
		fn := ls.CheckFunction(2)

		RegisterListener(&EventListener{
			Name:        "_anon_" + eventName,
			EventName:   eventName,
			HandleProto: fn.Proto,
		})
		return 0
	}))

	return tbl
}

func setResponseHeader(ls *lua.LState, resp *lua.LTable, key, value string) {
	hdr := resp.RawGetString("_headers")
	if hdr.Type() != lua.LTTable {
		hdr = ls.NewTable()
		resp.RawSetString("_headers", hdr)
	}
	hdr.(*lua.LTable).RawSetString(key, lua.LString(value))
}

func readResponseGlobals(ls *lua.LState) *LuaResponse {
	resp := ls.GetGlobal("Response")
	if resp == lua.LNil || resp.Type() != lua.LTTable {
		return &LuaResponse{
			Status:  200,
			Headers: map[string]string{"Content-Type": "application/json"},
		}
	}
	tbl := resp.(*lua.LTable)

	status := 200
	if v := tbl.RawGetString("_status"); v.Type() == lua.LTNumber {
		status = int(v.(lua.LNumber))
	}

	body := ""
	payload := tbl.RawGetString("_payload")
	if payload != lua.LNil {
		switch v := payload.(type) {
		case lua.LString:
			body = string(v)
		case lua.LNumber:
			body = fmt.Sprintf("%v", float64(v))
		case lua.LBool:
			if v {
				body = "true"
			} else {
				body = "false"
			}
		case *lua.LTable:
			goVal := tblToGoFast(v)
			js, err := json.Marshal(goVal)
			if err != nil {
				body = fmt.Sprintf(`{"error":"json encode: %v"}`, err)
			} else {
				body = string(js)
			}
		default:
			body = payload.String()
		}
	}

	headers := map[string]string{}
	if hdr := tbl.RawGetString("_headers"); hdr.Type() == lua.LTTable {
		hdr.(*lua.LTable).ForEach(func(k, v lua.LValue) {
			headers[lvToStringStatic(k)] = lvToStringStatic(v)
		})
	}

	if _, ok := headers["Content-Type"]; !ok {
		headers["Content-Type"] = "application/json"
	}

	return &LuaResponse{
		Status:  status,
		Headers: headers,
		Body:    body,
	}
}

func tblToGoFast(tbl *lua.LTable) any {
	arrLen := tbl.Len()

	if arrLen > 0 {
		arr := make([]any, arrLen)
		isArray := true

		tbl.ForEach(func(k lua.LValue, v lua.LValue) {
			if !isArray {
				return
			}
			if k.Type() == lua.LTNumber {
				idx := int(k.(lua.LNumber))
				if idx >= 1 && idx <= arrLen {
					arr[idx-1] = luaValueToGo(v)
					return
				}
			}
			isArray = false
		})

		if isArray {
			return arr
		}
	}

	m := make(map[string]any)
	tbl.ForEach(func(k lua.LValue, v lua.LValue) {
		m[lvToStringStatic(k)] = luaValueToGo(v)
	})
	if len(m) == 0 {
		return []any{}
	}
	return m
}

func luaValueToGo(v lua.LValue) any {
	switch val := v.(type) {
	case *lua.LNilType:
		return nil
	case lua.LBool:
		return bool(val)
	case lua.LNumber:
		f := float64(val)
		if f == float64(int64(f)) {
			return int64(f)
		}
		return f
	case lua.LString:
		return string(val)
	case *lua.LTable:
		return tblToGoFast(val)
	default:
		return v.String()
	}
}

func goValueToLua(ls *lua.LState, v any) lua.LValue {
	switch val := v.(type) {
	case nil:
		return lua.LNil
	case string:
		return lua.LString(val)
	case int:
		return lua.LNumber(val)
	case int64:
		return lua.LNumber(val)
	case float64:
		return lua.LNumber(val)
	case bool:
		return lua.LBool(val)
	case []byte:
		return lua.LString(string(val))
	case []any:
		tbl := ls.NewTable()
		for i, item := range val {
			tbl.RawSetInt(i+1, goValueToLua(ls, item))
		}
		return tbl
	case map[string]any:
		tbl := ls.NewTable()
		for k, v := range val {
			tbl.RawSetString(k, goValueToLua(ls, v))
		}
		return tbl
	default:
		return lua.LString(fmt.Sprintf("%v", val))
	}
}

func luaTableToGoMap(tbl *lua.LTable) map[string]any {
	result := make(map[string]any)
	tbl.ForEach(func(k lua.LValue, v lua.LValue) {
		key := lvToStringStatic(k)
		result[key] = luaValueToGo(v)
	})
	return result
}

func lvToStringStatic(v lua.LValue) string {
	if s, ok := v.(lua.LString); ok {
		return string(s)
	}
	return v.String()
}

func readResponseCookies(ls *lua.LState) []*http.Cookie {
	resp := ls.GetGlobal("Response")
	if resp == lua.LNil || resp.Type() != lua.LTTable {
		return nil
	}
	tbl := resp.(*lua.LTable)
	cookies := tbl.RawGetString("_cookies")
	if cookies == lua.LNil || cookies.Type() != lua.LTTable {
		return nil
	}

	var result []*http.Cookie
	cookies.(*lua.LTable).ForEach(func(_, v lua.LValue) {
		if v.Type() != lua.LTTable {
			return
		}
		ct := v.(*lua.LTable)
		c := &http.Cookie{
			Name:     lvToStringStatic(ct.RawGetString("name")),
			Value:    lvToStringStatic(ct.RawGetString("value")),
			Path:     "/",
			HttpOnly: true,
			Secure:   false,
			SameSite: http.SameSiteLaxMode,
		}

		if p := ct.RawGetString("path"); p != lua.LNil {
			c.Path = lvToStringStatic(p)
		}
		if d := ct.RawGetString("domain"); d != lua.LNil {
			c.Domain = lvToStringStatic(d)
		}
		if ma := ct.RawGetString("max_age"); ma != lua.LNil {
			if n, ok := ma.(lua.LNumber); ok {
				c.MaxAge = int(n)
			}
		}
		if sc := ct.RawGetString("secure"); sc == lua.LTrue {
			c.Secure = true
		}
		if ho := ct.RawGetString("http_only"); ho == lua.LFalse {
			c.HttpOnly = false
		}
		if ss := ct.RawGetString("same_site"); ss != lua.LNil {
			switch strings.ToLower(lvToStringStatic(ss)) {
			case "strict":
				c.SameSite = http.SameSiteStrictMode
			case "none":
				c.SameSite = http.SameSiteNoneMode
			case "default":
				c.SameSite = http.SameSiteDefaultMode
			default:
				c.SameSite = http.SameSiteLaxMode
			}
		}
		if c.SameSite == http.SameSiteNoneMode {
			// Browsers reject SameSite=None without Secure.
			c.Secure = true
		}

		result = append(result, c)
	})

	return result
}
