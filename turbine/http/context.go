package http

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"

	"github.com/memran/go-consolekit/console"
)

type Context struct {
	Response http.ResponseWriter
	Request  *http.Request
	status   int
	body     []byte
	params   map[string]string
	values   map[string]any
}

func NewContext(w http.ResponseWriter, r *http.Request) *Context {
	body, _ := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewBuffer(body))

	return &Context{
		Response: w,
		Request:  r,
		status:   http.StatusOK,
		body:     body,
		params:   make(map[string]string),
		values:   make(map[string]any),
	}
}

func (c *Context) Param(name string) string {
	return c.params[name]
}

func (c *Context) SetParam(name, value string) {
	c.params[name] = value
}

func (c *Context) Query(name string) string {
	return c.Request.URL.Query().Get(name)
}

func (c *Context) QueryDefault(name, def string) string {
	if v := c.Request.URL.Query().Get(name); v != "" {
		return v
	}
	return def
}

func (c *Context) Header(name string) string {
	return c.Request.Header.Get(name)
}

func (c *Context) SetHeader(key, value string) {
	c.Response.Header().Set(key, value)
}

func (c *Context) Status(code int) {
	c.status = code
	c.Response.WriteHeader(code)
}

func (c *Context) Body() []byte {
	return c.body
}

func (c *Context) BindJSON(v any) error {
	return json.Unmarshal(c.body, v)
}

func (c *Context) BindForm() (url.Values, error) {
	if err := c.Request.ParseForm(); err != nil {
		return nil, err
	}
	return c.Request.Form, nil
}

func (c *Context) JSON(status int, data any) {
	c.Response.Header().Set("Content-Type", "application/json")
	c.Response.WriteHeader(status)
	json.NewEncoder(c.Response).Encode(data)
}

func (c *Context) String(status int, text string) {
	c.Response.Header().Set("Content-Type", "text/plain")
	c.Response.WriteHeader(status)
	c.Response.Write([]byte(text))
}

func (c *Context) Bytes(status int, data []byte) {
	c.Response.WriteHeader(status)
	c.Response.Write(data)
}

func (c *Context) NoContent(status int) {
	c.Response.WriteHeader(status)
}

func (c *Context) Redirect(status int, target string) {
	http.Redirect(c.Response, c.Request, target, status)
}

func (c *Context) Method() string {
	return c.Request.Method
}

func (c *Context) Path() string {
	return c.Request.URL.Path
}

func (c *Context) Host() string {
	return c.Request.Host
}

func (c *Context) RemoteAddr() string {
	return c.Request.RemoteAddr
}

func (c *Context) UserAgent() string {
	return c.Request.UserAgent()
}

func (c *Context) ContentType() string {
	return c.Request.Header.Get("Content-Type")
}

func (c *Context) AcceptsJSON() bool {
	return console.NewStr(c.Request.Header.Get("Accept")).Contains("application/json")
}

func (c *Context) IsJSON() bool {
	return console.NewStr(c.ContentType()).StartsWith("application/json")
}

func (c *Context) Set(key string, value any) {
	c.values[key] = value
}

func (c *Context) Get(key string) any {
	return c.values[key]
}

type ResponseWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func NewResponseWriter(w http.ResponseWriter) *ResponseWriter {
	return &ResponseWriter{ResponseWriter: w, status: http.StatusOK}
}

func (w *ResponseWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *ResponseWriter) Write(p []byte) (int, error) {
	// Let the underlying writer sniff Content-Type on the first write; just
	// record that a response has started.
	w.wroteHeader = true
	return w.ResponseWriter.Write(p)
}

func (w *ResponseWriter) Status() int {
	return w.status
}

// Written reports whether the response headers have already been sent.
func (w *ResponseWriter) Written() bool {
	return w.wroteHeader
}

// Unwrap exposes the underlying writer to http.ResponseController.
func (w *ResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// Flush forwards to the underlying writer so streaming/SSE responses work.
func (w *ResponseWriter) Flush() {
	w.wroteHeader = true
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Hijack forwards to the underlying writer so WebSocket upgrades work.
func (w *ResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, fmt.Errorf("http.ResponseWriter does not implement http.Hijacker")
	}
	return h.Hijack()
}

// ReadFrom preserves the io.Copy fast path (e.g. http.ServeContent).
func (w *ResponseWriter) ReadFrom(r io.Reader) (int64, error) {
	w.wroteHeader = true
	if rf, ok := w.ResponseWriter.(io.ReaderFrom); ok {
		return rf.ReadFrom(r)
	}
	return io.Copy(w.ResponseWriter, r)
}
