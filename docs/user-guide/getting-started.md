# Getting Started (Lua)

This guide covers writing application logic in Lua for the Turbine framework.

## Prerequisites

- Go 1.25+ installed
- Turbine CLI built: `go build -o turbine ./cmd/turbine`

## Create a New Project

```sh
turbine init blog
cd blog
```

This creates a full project structure:

```
blog/
├── controllers/        # Lua route handlers
│   └── HomeController.lua
├── models/             # Data models
│   └── User.lua
├── middleware/         # HTTP middleware
│   └── Auth.lua
├── views/              # Templates
│   ├── layouts/
│   │   └── app.html
│   └── home.html
├── database/           # Database assets
│   ├── migrations/     # Lua schema migrations
│   └── seeders/        # Lua data seeders
├── jobs/               # Queue job handlers
├── events/             # Event definitions
├── listeners/          # Event listeners
├── commands/           # CLI command scripts
├── config/             # Lua config files
├── scripts/
│   ├── routes.lua      # Route definitions
│   └── preload/
├── public/             # Static assets
├── storage/
└── turbine.yml         # Framework config
```

## Start the Server

```sh
turbine serve
```

Server starts at `http://localhost:8080`.

## Your First Controller

`controllers/HomeController.lua` has already been generated:

```lua
local HomeController = {}

function HomeController.index()
    return Response:json({ message = "Welcome to Turbine!" })
end

return HomeController
```

This route is mapped in `scripts/routes.lua`:

```lua
Route.get("/", "HomeController.index")
```

Visit `http://localhost:8080/` to see the JSON response.

## Generate Code

```sh
turbine make controller UserController
turbine make model Post
turbine make migration create_posts_table
turbine make middleware Auth
```

## Key Concepts

- **Globals** — `Route`, `Request`, `Response`, `Json`, `Config`, `Log`, `View` are available in all Lua scripts
- **Controllers** — Each action is a function returning a `Response`
- **Routes** — Defined in `scripts/routes.lua` using the `Route` global
- **Models** — Data access via `db` module with table name convention matching
