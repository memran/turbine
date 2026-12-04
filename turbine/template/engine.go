package template

import (
	"bytes"
	"html/template"
	"io"
	"io/fs"
	"path/filepath"
	"sync"

	"github.com/memran/go-consolekit/console"
)

type Renderer interface {
	Render(w io.Writer, name string, data any) error
	RenderString(name string, data any) (string, error)
	RenderError(w io.Writer, status int, message string)
	AddFunc(name string, fn any)
	Load(pattern string) error
	Exists(name string) bool
	SetDevMode(enabled bool)
}

type Engine struct {
	dir       string
	mu        sync.RWMutex
	templates map[string]*template.Template
	funcMap   template.FuncMap
	fsys      fs.FS
	devMode   bool
}

func New(dir string) *Engine {
	return &Engine{
		dir:       dir,
		templates: make(map[string]*template.Template),
		funcMap:   make(template.FuncMap),
		devMode:   true,
	}
}

func NewFromFS(fsys fs.FS) *Engine {
	return &Engine{
		templates: make(map[string]*template.Template),
		funcMap:   make(template.FuncMap),
		fsys:      fsys,
	}
}

func (e *Engine) AddFunc(name string, fn any) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.funcMap[name] = fn
}

func (e *Engine) Load(pattern string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	var err error
	if e.fsys != nil {
		e.templates, err = parseFromFS(e.fsys, pattern, e.funcMap)
	} else {
		e.templates, err = parseFromDir(e.dir, pattern, e.funcMap)
	}
	return err
}

func (e *Engine) Render(w io.Writer, name string, data any) error {
	e.mu.RLock()
	tmpl, ok := e.templates[name]
	devMode := e.devMode
	e.mu.RUnlock()

	if !ok {
		tmpl, ok = e.templates[name+".html"]
		if !ok {
			if devMode {
				return e.renderFile(w, name, data)
			}
			return nil
		}
	}

	return tmpl.ExecuteTemplate(w, name, data)
}

func (e *Engine) RenderString(name string, data any) (string, error) {
	var buf bytes.Buffer
	if err := e.Render(&buf, name, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func (e *Engine) renderFile(w io.Writer, name string, data any) error {
	tmpl, err := template.New(name).Funcs(e.funcMap).ParseFiles(filepath.Join(e.dir, name))
	if err != nil {
		return err
	}
	return tmpl.Execute(w, data)
}

func parseFromDir(dir, pattern string, funcMap template.FuncMap) (map[string]*template.Template, error) {
	templates := make(map[string]*template.Template)
	paths, err := filepath.Glob(filepath.Join(dir, pattern))
	if err != nil {
		return nil, err
	}

	for _, path := range paths {
		name := console.File(path).Basename()
		tmpl := template.New(name).Funcs(funcMap)
		if _, err := tmpl.ParseFiles(path); err != nil {
			return nil, err
		}
		templates[name] = tmpl
	}

	return templates, nil
}

func parseFromFS(fsys fs.FS, pattern string, funcMap template.FuncMap) (map[string]*template.Template, error) {
	templates := make(map[string]*template.Template)
	tmpl := template.New("").Funcs(funcMap)
	tmpl, err := tmpl.ParseFS(fsys, pattern)
	if err != nil {
		return nil, err
	}

	for _, t := range tmpl.Templates() {
		templates[t.Name()] = tmpl
	}

	return templates, nil
}

func (e *Engine) RenderError(w io.Writer, status int, message string) {
	data := map[string]any{
		"Status":  status,
		"Message": message,
		"Error":   true,
	}

	err := e.Render(w, "error.html", data)
	if err != nil {
		w.Write([]byte("<h1>"))
		w.Write([]byte{byte('0' + status/100), byte('0' + (status/10)%10), byte('0' + status%10)})
		w.Write([]byte("</h1><p>"))
		w.Write([]byte(message))
		w.Write([]byte("</p>"))
	}
}

func (e *Engine) Exists(name string) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	_, ok := e.templates[name]
	if !ok {
		_, ok = e.templates[name+".html"]
	}
	return ok
}

func (e *Engine) SetDevMode(enabled bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.devMode = enabled
}
