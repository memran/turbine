# Views & Templates

The `View` global renders HTML templates from the `views/` directory.

## Rendering

```lua
-- In a controller
return Response:html(
    View:render("home.html", {
        title = "Home Page",
        name = "Alice",
    })
)
```

## Template Syntax

Templates use `{{ key }}` placeholders:

```html
<!-- views/welcome.html -->
<h1>Welcome, {{ name }}!</h1>
<p>You are logged in.</p>
```

## Passing Data

```lua
View:render("user/profile.html", {
    username = "alice",
    email = "alice@example.com",
    member_since = "2024",
})
```

```html
<div class="profile">
    <h2>{{ username }}</h2>
    <p>Email: {{ email }}</p>
    <p>Member since: {{ member_since }}</p>
</div>
```

## Layouts

Pongo2 uses `extends` and named blocks:

```html
<!-- views/layouts/app.html -->
<!DOCTYPE html>
<html>
<head>
    <title>{% block title %}My app{% endblock %}</title>
</head>
<body>
    {% block content %}{% endblock %}
</body>
</html>
```

```html
<!-- views/dashboard.html -->
{% extends "layouts/app.html" %}

{% block title %}Dashboard{% endblock %}

{% block content %}
    <h1>Welcome, {{ name }}</h1>
{% endblock %}
```

## Using with Controllers

```lua
function HomeController.index()
    local user = getCurrentUser()
    return Response:html(
        View:render("dashboard.html", {
            name = user.name,
            notifications = 5,
        })
    )
end
```

## Template Locations

Templates are loaded from the `views/` directory relative to the project root. Subdirectories are supported:

```lua
View:render("admin/dashboard.html", data)
```
