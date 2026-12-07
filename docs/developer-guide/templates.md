# Templates

Turbine supports two template engines: Go's standard `html/template` and `pongo2` (Django/Jinja2 syntax).

## Configuration

```yaml
view:
  enabled: true
  engine: html      # "html" or "pongo2"
```

## Go html/template

```go
eng := template.New("views")
eng.AddFunc("uppercase", strings.ToUpper)
eng.Load("*.html")
```

Uses standard Go template syntax:

```html
<!-- views/home.html -->
<h1>{{ .Title }}</h1>
<p>{{ .Message }}</p>
```

## Pongo2 (Django Syntax)

```go
eng := template.NewPongo2("views")
eng.AddFunc("slugify", mySlugFunc)
```

Uses Pongo2/Django syntax:

```html
<!-- views/home.html -->
<h1>{{ title }}</h1>
{% if user %}
    <p>Welcome, {{ user.name }}</p>
{% endif %}
```

## Rendering

```go
// Render to writer
err := eng.Render(w, "home.html", map[string]any{
    "Title": "Home",
})

// Render to string
html, err := eng.RenderString("home.html", data)

// Render error page
eng.RenderError(w, 404, "Page not found")

// Check existence
if eng.Exists("home.html") { ... }
```

## Lua Access

Templates are accessible from Lua via the `View` global:

```lua
View:render("home.html", { title = "Welcome" })
```

Pongo2 is the default engine. It supports `{{ variable }}`, filters, `{% if %}`, `{% for %}`, `{% extends %}`, and `{% block %}`. Set `view.engine: go` to use Go `html/template` instead.

## FS Support

```go
eng := template.NewFromFS(embedFS)
```

Use Go 1.16+ `embed.FS` for compiled-in templates.
