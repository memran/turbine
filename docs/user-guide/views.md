# Views & Templates

The `View` global renders HTML templates from the `views/` directory.

## Rendering

```lua
-- In a controller
return Response:html(
    View.render("home.html", {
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
View.render("user/profile.html", {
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

```html
<!-- views/layouts/app.html -->
<!DOCTYPE html>
<html>
<head>
    <title>{{ title }}</title>
</head>
<body>
    {{ content }}
</body>
</html>
```

## Using with Controllers

```lua
function HomeController.index()
    local user = getCurrentUser()
    return Response:html(
        View.render("dashboard.html", {
            name = user.name,
            notifications = 5,
        })
    )
end
```

## Template Locations

Templates are loaded from the `views/` directory relative to the project root. Subdirectories are supported:

```lua
View.render("admin/dashboard.html", data)
```
