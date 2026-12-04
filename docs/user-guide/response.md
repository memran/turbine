# Response

The `Response` global is a fluent response builder. Call methods with `:` (colon) syntax to chain.

## Methods

### json(data)
Sets JSON response with `application/json` content type.

```lua
return Response:json({ message = "Hello" })
return Response:json({ users = { "Alice", "Bob" } })
```

### status(code)
Sets the HTTP status code. Returns self for chaining.

```lua
return Response:status(201):json({ created = item })
return Response:status(404):json({ error = "Not found" })
return Response:status(422):json({ errors = { name = "Required" } })
```

### html(html_str)
Sets HTML response with `text/html` content type.

```lua
return Response:html("<h1>Hello World</h1>")
```

### text(str)
Sets plain text response with `text/plain` content type.

```lua
return Response:text("OK")
```

### redirect(url, code)
Sets redirect response. Default status is 302.

```lua
return Response:redirect("/dashboard")
return Response:redirect("https://example.com", 301)
```

### no_content()
Sets a 204 No Content response with no body.

```lua
return Response:no_content()
```

## Response Structure

Internally, `Response` stores:
- `_status` — HTTP status code (default: 200)
- `_headers` — Table of response headers
- `_body` — Response body string

## Examples

```lua
-- Successful creation
function UserController.store()
    local user = { id = 1, name = "Alice" }
    return Response:status(201):json(user)
end

-- Error response
function UserController.show()
    local id = Request:input("id")
    if not userExists(id) then
        return Response:status(404):json({ error = "User not found" })
    end
    return Response:json(getUser(id))
end

-- Redirect after form submit
function LoginController.store()
    -- process login...
    return Response:redirect("/dashboard")
end

-- API health check
function HealthController.index()
    return Response:json({ status = "ok", time = os.time() })
end
```
