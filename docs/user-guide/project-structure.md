# Project Structure

A Turbine project follows a Laravel-inspired directory layout.

```
project/
├── controllers/        Lua controller files
├── models/             Lua model definitions
├── middleware/         Lua HTTP middleware
├── views/              HTML templates
│   └── layouts/        Layout templates
├── database/           Database assets
│   ├── migrations/     Lua schema migrations
│   └── seeders/        Lua data seeders
├── jobs/               Queue job handler scripts
├── events/             Event definition scripts
├── listeners/          Event listener scripts
├── commands/           CLI command scripts
├── config/             Application configuration (Lua)
├── scripts/            Lua scripts directory
│   ├── routes.lua      Route definitions (required)
│   ├── preload/        Scripts auto-loaded at startup
│   └── routes/         Auto-registered route files
├── public/             Static files (CSS, JS, images)
├── storage/            Storage directories
│   ├── app/
│   ├── logs/
│   └── cache/
└── turbine.yml         Framework configuration (YAML)
```

## Conventions

### Controllers
- File: `controllers/<Name>Controller.lua`
- PascalCase naming
- Actions: `index`, `show`, `store`, `update`, `destroy`
- Registered in routes via `<Name>Controller.<action>`

### Models
- File: `models/<Name>.lua`
- Table name: snake_case plural of model name (e.g., `User` → `users`)
- Fields: `fillable()`, `hidden()`, `rules()`, `relationships()`

### Migrations
- File: `database/migrations/<YYYYMMDDHHMMSS>_<description>.lua`
- Returns `{ name, up = fn(schema), down = fn(schema) }` using the Lua schema DSL (`schema:create`, `schema:table`, `schema:drop`)

### Middleware
- File: `middleware/<Name>.lua`
- Must implement `handle()` function
- Return `Response` to short-circuit request, nil to pass through

## Route Resolution

When you write `Route.get("/users", "UserController.index")`, the framework:

1. Resolves `UserController.index` to file `controllers/UserController.lua`
2. Looks for a global function named `index`
3. Calls it with per-request globals (Request, Response) already set

Search order for route targets:
1. `scripts/<file>`
2. `scripts/routes/<file>`
3. `controllers/<file>`

Middleware resolves from `scripts/<Name>.lua`, `scripts/middleware/<Name>.lua`, then `middleware/<Name>.lua`.

Models resolve by table convention (`User` → `users`); the optional `models/` directory is metadata for larger applications. Listener modules are discovered from `events/` in the current release.
