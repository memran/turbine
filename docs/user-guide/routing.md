# Routing

Routes are defined in `scripts/routes.lua` using the `Route` global. The `Route` table is available in all Lua scripts without requiring any module.

## Basic Routes

```lua
-- GET request
Route.get("/", "HomeController.index")

-- POST request
Route.post("/users", "UserController.store")

-- PUT request
Route.put("/users/:id", "UserController.update")

-- PATCH request
Route.patch("/users/:id", "UserController.update")

-- DELETE request
Route.delete("/users/:id", "UserController.destroy")
```

## Resource Routes

```lua
Route.resource("/users", "UserController")
```

This creates 8 routes automatically:

| Method | URI | Action |
|---|---|---|
| GET | `/users` | `index` |
| GET | `/users/new` | `new` |
| GET | `/users/:id` | `show` |
| GET | `/users/:id/edit` | `edit` |
| POST | `/users` | `store` |
| PUT | `/users/:id` | `update` |
| PATCH | `/users/:id` | `update` |
| DELETE | `/users/:id` | `destroy` |

## Route Parameters

```lua
Route.get("/users/:id", "UserController.show")
Route.get("/posts/:postId/comments/:commentId", "CommentController.show")
```

Access parameters in the controller:

```lua
function UserController.show()
    local id = Request.params["id"]    -- direct access
    local id = Request:input("id")     -- via input helper
    -- ...
end
```

## Organizing Routes

Split routes into multiple files:

```lua
-- scripts/api.lua
Route.get("/api/users", "api.UserController.index")
Route.post("/api/users", "api.UserController.store")
```

Then load from `scripts/routes.lua`:

```lua
dofile("scripts/api.lua")
```

## Auto-Registered Routes

Scripts placed in `scripts/routes/` are automatically registered as both GET and POST routes. For example, `scripts/routes/health.lua` becomes accessible at `/health` via GET and POST.

For more control, explicitly register routes in `routes.lua` instead.
