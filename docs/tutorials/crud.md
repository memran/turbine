# CRUD Example

This is a complete create/read/update/delete resource for a `posts` table. It uses JSON endpoints and the Lua query builder. Copy the files into a Turbine project and run the migration.

## Migration

Create `database/migrations/<timestamp>_create_posts_table.lua`:

```lua
return {
    name = "create_posts_table",

    up = function(schema)
        schema:create("posts", function(t)
            t:id()
            t:string("title")
            t:text("body"):nullable()
            t:boolean("published"):default(false)
            t:timestamps()
        end)
    end,

    down = function(schema)
        schema:drop("posts")
    end,
}
```

```sh
turbine migrate
```

## Controller

Create `controllers/PostController.lua`:

```lua
local db = require("db")

local PostController = {}

local function findPost(id)
    return db.Post.query():where("id", id):first()
end

function PostController.index()
    local page = math.max(tonumber(Request:query("page")) or 1, 1)
    local perPage = math.min(math.max(tonumber(Request:query("per_page")) or 20, 1), 100)

    local query = db.Post.query()

    local published = Request:query("published")
    if published == "true" or published == "1" then
        query:where("published", true)
    elseif published == "false" or published == "0" then
        query:where("published", false)
    end

    local total = query:count()
    local posts = query
        :orderBy("id", "DESC")
        :limit(perPage)
        :offset((page - 1) * perPage)
        :get()

    return Response:json({
        data = posts,
        page = page,
        per_page = perPage,
        total = total,
    })
end

function PostController.show()
    local post = findPost(tonumber(Request:param("id")))
    if not post then
        return Response:status(404):json({ error = "Post not found" })
    end
    return Response:json(post)
end

function PostController.store()
    local title = Request:input("title")
    local body = Request:input("body")

    if title == "" then
        return Response:status(422):json({ error = "title is required" })
    end

    local post = db.Post.create({
        title = title,
        body = body,
        published = false,
    })

    return Response:status(201):json(post)
end

function PostController.update()
    local id = tonumber(Request:param("id"))
    local post = findPost(id)

    if not post then
        return Response:status(404):json({ error = "Post not found" })
    end

    local data = {}

    if Request:input("title") ~= "" then
        data.title = Request:input("title")
    end

    if Request:input("body") ~= "" then
        data.body = Request:input("body")
    end

    local published = Request:json("published")
    if published ~= nil then
        data.published = published
    end

    if next(data) ~= nil then
        db.Post.update(id, data)
    end

    return Response:json(db.Post.find(id))
end

function PostController.destroy()
    local id = tonumber(Request:param("id"))

    if not findPost(id) then
        return Response:status(404):json({ error = "Post not found" })
    end

    db.Post.delete(id)
    return Response:no_content()
end

_G.index = PostController.index
_G.show = PostController.show
_G.store = PostController.store
_G.update = PostController.update
_G.destroy = PostController.destroy

return PostController
```

## Routes

Add to `scripts/routes.lua`:

```lua
Route.get("/api/posts", "PostController.index")
Route.get("/api/posts/{id}", "PostController.show")
Route.post("/api/posts", "PostController.store")
Route.put("/api/posts/{id}", "PostController.update")
Route.patch("/api/posts/{id}", "PostController.update")
Route.delete("/api/posts/{id}", "PostController.destroy")
```

You can also use resource routing:

```lua
-- Maps index/new/show/edit/store/update/destroy actions.
Route.resource("/posts", "PostController")
```

## API examples

Create:

```sh
curl -X POST http://localhost:8080/api/posts \
  -H "Content-Type: application/json" \
  -d '{"title":"First post","body":"Hello from Turbine"}'
```

List only published posts:

```sh
curl "http://localhost:8080/api/posts?published=true&page=1&per_page=10"
```

Read:

```sh
curl http://localhost:8080/api/posts/1
```

Update:

```sh
curl -X PATCH http://localhost:8080/api/posts/1 \
  -H "Content-Type: application/json" \
  -d '{"title":"Updated title","published":true}'
```

Delete:

```sh
curl -X DELETE http://localhost:8080/api/posts/1
```

## Optional HTML list

Add a browser route. Inline route functions cannot capture locals from `routes.lua`, so require the module inside the function:

```lua
Route.get("/posts", function()
    local db = require("db")
    local posts = db.Post.query():orderBy("id", "DESC"):get()
    return View:render("posts.html", { posts = posts })
end)
```

Create `views/posts.html`:

```html
<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <title>Posts</title>
</head>
<body>
  <h1>Posts</h1>
  <ul>
    {% for post in posts %}
      <li>
        <strong>{{ post.title }}</strong>
        {% if post.published %}<span>published</span>{% endif %}
        <p>{{ post.body }}</p>
      </li>
    {% endfor %}
  </ul>
</body>
</html>
```

`View:render` injects `csrf_token` from the session when one exists. If you add browser forms that change state, pair them with the `Csrf` middleware pattern from `admin-starter/middleware/Csrf.lua`.

## Important details

- **Mass assignment:** `db.Model.create` and `db.Model.update` accept every field in the table you pass. Build the table explicitly; never pass `Json.decode(Request.body)` directly to the query builder.
- **Input resolution order:** `Request:input` checks route params, query parameters, form values, then the JSON body. Use `Request:json("field")` when you need a boolean or number from JSON without string conversion.
- **Partial updates:** only add fields to the update table when the request supplied them. Passing an empty table performs no update.
- **Soft deletes:** if the table has a `deleted_at` column, `db.Model.delete` performs a soft delete, reads exclude deleted rows by default, and `withTrashed()` / `onlyTrashed()` change the scope. Use `forceDelete(id)` to remove a row permanently.
- **Transactions:** wrap multi-table writes in `db:transaction(function(tx) ... end)`. Returning normally commits; raising an error rolls back.

## Next steps

- [Database module](../modules/database.md) — the full query builder and relationship API.
- [Migrations module](../modules/migrations.md) — schema DSL and seeders.
- [Build a task API](build-a-task-api.md) — add authentication and ownership checks.
