package template

import (
	"bytes"
	"io"
	"io/fs"
	"path/filepath"
	"sync"

	pongo2 "github.com/flosch/pongo2/v6"
	"github.com/memran/go-consolekit/console"
)

type Pongo2Engine struct {
	dir       string
	mu        sync.RWMutex
	funcMap   map[string]any
	fsys      fs.FS
	templates map[string]*pongo2.Template
	set       *pongo2.TemplateSet
	devMode   bool
}

func NewPongo2(dir string) *Pongo2Engine {
	e := &Pongo2Engine{
		dir:       dir,
		funcMap:   make(map[string]any),
		templates: make(map[string]*pongo2.Template),
	}
	if dir != "" {
		e.set = pongo2.NewSet("app", pongo2.MustNewLocalFileSystemLoader(dir))
	}
	return e
}

func NewPongo2FromFS(fsys fs.FS) *Pongo2Engine {
	e := &Pongo2Engine{
		funcMap:   make(map[string]any),
		fsys:      fsys,
		templates: make(map[string]*pongo2.Template),
	}
	if fsys != nil {
		e.set = pongo2.NewSet("app", pongo2.NewFSLoader(fsys))
	}
	return e
}

func (e *Pongo2Engine) AddFunc(name string, fn any) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.funcMap[name] = fn
}

func (e *Pongo2Engine) getTemplate(name string) (*pongo2.Template, error) {
	e.mu.RLock()
	tpl, ok := e.templates[name]
	devMode := e.devMode
	e.mu.RUnlock()

	if ok && !devMode {
		return tpl, nil
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	if tpl, ok := e.templates[name]; ok && !devMode {
		return tpl, nil
	}

	var err error
	if e.set != nil {
		tpl, err = e.set.FromFile(name)
	} else {
		path := filepath.Join(e.dir, name)
		tpl, err = pongo2.FromFile(path)
	}
	if err != nil {
		return nil, err
	}

	e.templates[name] = tpl
	return tpl, nil
}

func (e *Pongo2Engine) Render(w io.Writer, name string, data any) error {
	tpl, err := e.getTemplate(name)
	if err != nil {
		return err
	}

	ctx := toPongoContext(data)
	result, err := tpl.Execute(ctx)
	if err != nil {
		return err
	}

	_, err = io.WriteString(w, result)
	return err
}

func (e *Pongo2Engine) RenderString(name string, data any) (string, error) {
	var buf bytes.Buffer
	if err := e.Render(&buf, name, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func (e *Pongo2Engine) RenderError(w io.Writer, status int, message string) {
	output, err := pongo2.RenderTemplateString("{{ status }}: {{ message }}", pongo2.Context{"status": status, "message": message})
	if err != nil {
		w.Write([]byte(message))
		return
	}
	w.Write([]byte(output))
}

func (e *Pongo2Engine) Load(pattern string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	paths, err := filepath.Glob(filepath.Join(e.dir, pattern))
	if err != nil {
		return err
	}

	for _, path := range paths {
		rel, _ := filepath.Rel(e.dir, path)
		name := console.File(path).Basename()
		templateName := rel
		if templateName == "" {
			templateName = name
		}
		if _, exists := e.templates[templateName]; exists {
			continue
		}
		var tpl *pongo2.Template
		if e.set != nil {
			tpl, err = e.set.FromFile(rel)
		} else {
			tpl, err = pongo2.FromFile(path)
		}
		if err != nil {
			return err
		}
		e.templates[templateName] = tpl
	}

	return nil
}

func (e *Pongo2Engine) Exists(name string) bool {
	e.mu.RLock()
	_, ok := e.templates[name]
	e.mu.RUnlock()
	return ok
}

func (e *Pongo2Engine) SetDevMode(enable bool) {
	e.mu.Lock()
	e.devMode = enable
	e.mu.Unlock()
}

func toPongoContext(data any) pongo2.Context {
	switch d := data.(type) {
	case map[string]any:
		ctx := make(pongo2.Context, len(d))
		for k, v := range d {
			ctx[k] = v
		}
		return ctx
	case pongo2.Context:
		return d
	default:
		return pongo2.Context{"data": d}
	}
}
