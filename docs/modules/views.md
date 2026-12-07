# Views and Templates

Turbine renders HTML from the `views/` directory. Pongo2 is the default engine; Go `html/template` is available with `view.engine: go`.

## Render from Lua

`View:render(name, data)` returns the rendered string. Call it with a colon:

```lua
return Response:html(
    View:render("tasks.html", {
        title = "Tasks",
        tasks = tasks,
    })
)
```

`View:render` sets the response `Content-Type` to `text/html`. It also injects `csrf_token` from the current session metadata when one exists.

## Pongo2 syntax

```html
<!-- views/tasks.html -->
<h1>{{ title }}</h1>

{% if tasks %}
  <ul>
    {% for task in tasks %}
      <li>
        {{ task.title }}
        {% if task.done %}<strong>done</strong>{% endif %}
      </li>
    {% endfor %}
  </ul>
{% else %}
  <p>No tasks yet.</p>
{% endif %}
```

### Layouts

```html
<!-- views/layouts/app.html -->
<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <title>{% block title %}My app{% endblock %}</title>
</head>
<body>
  {% block content %}{% endblock %}
</body>
</html>
```

```html
<!-- views/tasks.html -->
{% extends "layouts/app.html" %}

{% block title %}Tasks{% endblock %}

{% block content %}
  <h1>Tasks</h1>
  <ul>
    {% for task in tasks %}
      <li>{{ task.title }}</li>
    {% endfor %}
  </ul>
{% endblock %}
```

### Filters

Pongo2 filters use the `|` syntax:

```html
{{ title|upper }}
{{ body|safe }}
{{ count|default:0 }}
```

Only use `|safe` for trusted HTML. Normal interpolation is escaped.

## Go html/template

Set the engine in `turbine.yml`:

```yaml
view:
  engine: go
```

Templates then use standard Go syntax:

```html
<h1>{{ .Title }}</h1>
<p>{{ .Message }}</p>
```

## Go API

```go
import "github.com/memran/turbine/turbine/template"

eng := template.New("views")
eng.AddFunc("uppercase", strings.ToUpper)
if err := eng.Load("*.html"); err != nil {
    log.Fatal(err)
}

html, err := eng.RenderString("home.html", map[string]any{
    "Title": "Home",
})
```

Pongo2:

```go
eng := template.NewPongo2("views")
eng.AddFunc("slugify", slugify)
eng.SetDevMode(true)
```

The `template.Renderer` interface:

```go
type Renderer interface {
    Render(w io.Writer, name string, data any) error
    RenderString(name string, data any) (string, error)
    RenderError(w io.Writer, status int, message string)
    AddFunc(name string, fn any)
    Load(pattern string) error
    Exists(name string) bool
    SetDevMode(enabled bool)
}
```

## Configuration

```yaml
view:
  engine: pongo2   # pongo2 (default) or go
```

Template files are resolved under `views/`. Subdirectories work:

```lua
View:render("admin/users.html", { users = users })
```

Template names are validated: absolute paths and `..` traversal are rejected.

## Caching and reloads

- Pongo2 caches parsed templates after first use.
- `SetDevMode(true)` allows file reload on render when templates are not preloaded.
- In development, changing a template may still require a restart if it was already cached.
- `View:render` automatically adds `csrf_token` when a session is available; pass it through in forms:

```html
<form method="post" action="/tasks">
  <input type="hidden" name="_token" value="{{ csrf_token }}">
  <input name="title">
  <button type="submit">Create</button>
</form>
```

CSRF validation itself is middleware. The admin starter's `middleware/Csrf.lua` is a complete reference implementation.

## Related pages

- [HTTP and routing](http.md)
- [Templates deep dive](../developer-guide/templates.md)
- [Auth](auth.md)
