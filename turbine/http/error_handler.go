package http

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/memran/turbine/turbine/lua"
)

func RenderLuaError(w http.ResponseWriter, r *http.Request, detail *lua.LuaErrorDetail, mode string) {
	accept := r.Header.Get("Accept")
	isJSON := strings.Contains(accept, "application/json")

	if isJSON {
		renderLuaErrorJSON(w, detail, mode)
		return
	}

	userHTML, err := readUserErrorTemplate("views/errors/error.html")
	if err == nil && userHTML != "" {
		rendered := renderUserErrorTemplate(userHTML, detail, r, mode)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(rendered))
		return
	}

	renderLuaErrorHTML(w, r, detail, mode)
}

func renderLuaErrorJSON(w http.ResponseWriter, detail *lua.LuaErrorDetail, mode string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusInternalServerError)

	if mode != "development" {
		// Do not leak runtime messages (they often contain SQL, paths, or
		// internal identifiers) to production clients.
		json.NewEncoder(w).Encode(map[string]any{"error": "Internal Server Error"})
		return
	}

	resp := map[string]any{
		"error":   detail.Message,
		"file":    detail.File,
		"line":    detail.Line,
		"context": detail.Context,
		"stack":   detail.StackFrames,
	}

	json.NewEncoder(w).Encode(resp)
}

func renderLuaErrorHTML(w http.ResponseWriter, r *http.Request, detail *lua.LuaErrorDetail, mode string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusInternalServerError)

	if mode != "development" {
		renderProductionErrorHTML(w, detail)
		return
	}

	var sb strings.Builder
	sb.WriteString(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>Lua Error — Turbine</title>
<style>
*{margin:0;padding:0;box-sizing:border-box}
body{font-family:SF Mono,Menlo,Monaco,Consolas,monospace;font-size:14px;background:#1a1a2e;color:#e0e0e0;line-height:1.6}
.container{max-width:960px;margin:0 auto;padding:2rem}
.header{background:#16213e;border:1px solid #0f3460;border-radius:8px 8px 0 0;padding:1.5rem 2rem;border-bottom:3px solid #e94560}
.header h1{color:#e94560;font-size:1.5rem;margin-bottom:.5rem;font-weight:600}
.header .message{color:#ff6b81;font-size:1.1rem;word-break:break-all}
.header .location{margin-top:1rem;color:#a0a0b0;font-size:.9rem}
.header .location code{color:#e0e0e0;background:#0f3460;padding:2px 6px;border-radius:3px}
.section{border:1px solid #0f3460;border-top:none;padding:1.5rem 2rem;background:#16213e}
.section:last-of-type{border-radius:0 0 8px 8px}
.section-title{color:#7c83ff;font-size:1rem;margin-bottom:1rem;font-weight:600;cursor:pointer;user-select:none}
.section-title::before{content:'▼ ';font-size:.8rem}
.source{background:#1a1a2e;border-radius:6px;overflow:hidden}
.source-line{display:flex;padding:1px 0}
.source-line.error{background:rgba(233,69,96,0.15)}
.source-line.error .source-code{color:#e94560}
.source-num{width:48px;text-align:right;padding-right:16px;color:#505070;user-select:none;flex-shrink:0}
.source-line.error .source-num{color:#e94560;font-weight:600}
.source-code{padding-left:16px;white-space:pre;overflow-x:auto;flex:1}
.stack-frame{display:flex;padding:4px 0;border-bottom:1px solid #0f3460;font-size:.85rem}
.stack-frame:last-child{border-bottom:none}
.stack-file{color:#7c83ff;width:280px;flex-shrink:0}
.stack-line{color:#505070;width:48px;text-align:right;padding-right:16px;flex-shrink:0}
.stack-func{color:#e0e0e0}
.req-info{display:grid;grid-template-columns:100px 1fr;gap:4px 16px;font-size:.85rem}
.req-label{color:#505070}
.req-value{color:#e0e0e0;word-break:break-all}
.footer{text-align:center;padding:1rem;color:#505070;font-size:.75rem}
.footer a{color:#7c83ff;text-decoration:none}
</style>
</head>
<body>
<div class="container">
<div class="header">
`)

	sb.WriteString(fmt.Sprintf(`<h1>Lua Runtime Error</h1>
<div class="message">%s</div>
<div class="location"><code>%s:%d</code></div>
</div>
`, html.EscapeString(detail.Message), html.EscapeString(detail.File), detail.Line))

	if len(detail.Context) > 0 {
		sb.WriteString(`<div class="section">
<div class="section-title">Source</div>
<div class="source">`)
		for _, sl := range detail.Context {
			cls := ""
			numCls := ""
			if sl.IsError {
				cls = " error"
				numCls = " error"
			}
			sb.WriteString(fmt.Sprintf(`<div class="source-line%s">`, cls))
			sb.WriteString(fmt.Sprintf(`<span class="source-num%s">%d</span>`, numCls, sl.Number))
			sb.WriteString(fmt.Sprintf(`<span class="source-code%s">%s</span>`, cls, html.EscapeString(sl.Code)))
			sb.WriteString("</div>\n")
		}
		sb.WriteString(`</div></div>`)
	}

	if len(detail.StackFrames) > 0 {
		sb.WriteString(`<div class="section">
<div class="section-title">Stack Trace</div>`)
		for _, f := range detail.StackFrames {
			sb.WriteString(fmt.Sprintf(`<div class="stack-frame">
<span class="stack-file">%s</span>
<span class="stack-line">%d</span>
<span class="stack-func">in %s</span>
</div>`,
				html.EscapeString(f.File), f.Line, html.EscapeString(f.Function)))
		}
		sb.WriteString("</div>")
	}

	sb.WriteString(fmt.Sprintf(`<div class="section">
<div class="section-title">Request</div>
<div class="req-info">
<span class="req-label">Method</span><span class="req-value">%s</span>
<span class="req-label">Path</span><span class="req-value">%s</span>
<span class="req-label">Query</span><span class="req-value">%s</span>
</div>
</div>`,
		html.EscapeString(r.Method),
		html.EscapeString(r.URL.Path),
		html.EscapeString(r.URL.RawQuery),
	))

	sb.WriteString(`<div class="footer">
Powered by <a href="https://github.com/memran/turbine">Turbine Framework</a>
</div>
</div>
</body>
</html>`)

	w.Write([]byte(sb.String()))
}

func renderProductionErrorHTML(w http.ResponseWriter, detail *lua.LuaErrorDetail) {
	var sb strings.Builder
	sb.WriteString(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>Application Error — Turbine</title>
<style>
*{margin:0;padding:0;box-sizing:border-box}
body{font-family:system-ui,-apple-system,sans-serif;font-size:16px;background:#f5f5f5;color:#333;display:flex;align-items:center;justify-content:center;min-height:100vh}
.card{background:#fff;border:1px solid #e0e0e0;border-radius:8px;padding:3rem;max-width:600px;width:100%%;box-shadow:0 4px 12px rgba(0,0,0,0.05)}
.card h1{color:#e94560;font-size:1.5rem;margin-bottom:1rem}
.card p{color:#666;margin-bottom:1rem;line-height:1.6}
.card .file{background:#f8f8f8;border:1px solid #e0e0e0;border-radius:4px;padding:.75rem 1rem;font-family:monospace;font-size:.85rem;color:#555;word-break:break-all}
</style>
</head>
<body>
<div class="card">
`)
	sb.WriteString(`<h1>Application Error</h1>
<p>Something went wrong while processing your request. The error has been logged for review.</p>
`)
	sb.WriteString(`</div></body></html>`)

	w.Write([]byte(sb.String()))
}

func GetLuaErrorDetail(err error, scriptDir string) *lua.LuaErrorDetail {
	if err == nil {
		return nil
	}

	detail := lua.ParseLuaError(err, scriptDir)
	if detail == nil || detail.File == "" {
		detail = &lua.LuaErrorDetail{
			Message: err.Error(),
			File:    "(unknown)",
			Line:    0,
		}
	}
	return detail
}

func panicLogDir() string {
	return "storage/logs"
}

func WritePanicLog(stack string, r *http.Request) error {
	timestamp := strconv.FormatInt(nowUnixHTTP(), 10)
	// Nanosecond suffix: a one-second filename collided when several requests
	// panicked together and overwrote each other's logs.
	id := strconv.FormatInt(time.Now().UnixNano(), 10)
	filename := fmt.Sprintf("panic-%s.log", id)
	path := panicLogDir() + "/" + filename

	content := fmt.Sprintf("=== PANIC ===\nTime: %s\nMethod: %s\nPath: %s\nQuery: %s\nRemote: %s\n\n%s\n",
		timestamp,
		r.Method,
		r.URL.Path,
		r.URL.RawQuery,
		r.RemoteAddr,
		stack,
	)

	return writeFile(path, content)
}

type ServerErrorResponse struct {
	Error string `json:"error"`
}

func WriteErrorResponse(w http.ResponseWriter, status int, msg string) {
	contentType := w.Header().Get("Content-Type")
	if contentType == "" {
		w.Header().Set("Content-Type", "application/json")
	}
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(ServerErrorResponse{Error: msg})
}

func nowUnixHTTP() int64 {
	return time.Now().Unix()
}

func writeFile(path string, data string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(data), 0644)
}

func readUserErrorTemplate(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func renderUserErrorTemplate(tmpl string, detail *lua.LuaErrorDetail, r *http.Request, mode string) string {
	result := tmpl

	message := detail.Message
	file := detail.File
	line := fmt.Sprintf("%d", detail.Line)
	if mode != "development" {
		message = "Internal Server Error"
		file = ""
		line = ""
	}

	result = replacePlaceholder(result, "name", "Turbine")
	result = replacePlaceholder(result, "message", html.EscapeString(message))
	result = replacePlaceholder(result, "file", html.EscapeString(file))
	result = replacePlaceholder(result, "line", line)
	result = replacePlaceholder(result, "method", html.EscapeString(r.Method))
	result = replacePlaceholder(result, "path", html.EscapeString(r.URL.Path))

	if mode != "development" {
		result = replacePlaceholder(result, "context", "")
		result = replacePlaceholder(result, "stack", "")
		return result
	}

	var ctxBuilder strings.Builder
	for _, sl := range detail.Context {
		if sl.IsError {
			ctxBuilder.WriteString(fmt.Sprintf(`<div class="error-line">%d: %s</div>`,
				sl.Number, html.EscapeString(sl.Code)))
		} else {
			ctxBuilder.WriteString(fmt.Sprintf(`<div class="normal-line">%d: %s</div>`,
				sl.Number, html.EscapeString(sl.Code)))
		}
	}
	result = replacePlaceholder(result, "context", ctxBuilder.String())

	var stackBuilder strings.Builder
	if len(detail.StackFrames) > 0 {
		stackBuilder.WriteString(`<div class="stack-title">Stack Trace</div>`)
		for _, f := range detail.StackFrames {
			stackBuilder.WriteString(fmt.Sprintf(`<div class="stack-frame"><span class="stack-file">%s:%d</span><span class="stack-func">%s</span></div>`,
				html.EscapeString(f.File), f.Line, html.EscapeString(f.Function)))
		}
	}
	result = replacePlaceholder(result, "stack", stackBuilder.String())

	return result
}

func replacePlaceholder(s, key, value string) string {
	result := strings.ReplaceAll(s, "{{ "+key+" }}", value)
	result = strings.ReplaceAll(result, "{{"+key+"}}", value)
	return result
}
