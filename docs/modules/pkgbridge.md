# pkgbridge

`pkgbridge` exposes in-process Go modules to Lua as `require("name")` modules.

> Security note: bridged packages run with the full privileges of the application process. There is no sandbox between a bridged module and the host. Only register trusted packages.

## Go API

```go
type ModuleRegistration struct {
    Name   string
    Loader lua.LGFunction
}

manager := pkgbridge.New(logger)
manager.Register(pkgbridge.ModuleRegistration{
    Name:   "mathx",
    Loader: loadMathX,
})

manager.RegisterMany([]pkgbridge.ModuleRegistration{...})
manager.ApplyToEngine(luaEngine)
manager.Modules()
```

`LoadFromPackage` accepts any value implementing:

```go
type ExternalLoader interface {
    TurbineModules() []pkgbridge.ModuleRegistration
}
```

## Complete example

```go
package mathx

import (
    lua "github.com/yuin/gopher-lua"
    "github.com/memran/turbine/turbine/pkgbridge"
)

func Modules() []pkgbridge.ModuleRegistration {
    return []pkgbridge.ModuleRegistration{
        {Name: "mathx", Loader: Loader},
    }
}

// Provider implements pkgbridge.ExternalLoader.
type Provider struct{}

func (Provider) TurbineModules() []pkgbridge.ModuleRegistration {
    return Modules()
}

func Loader(ls *lua.LState) int {
    mod := ls.NewTable()

    mod.RawSetString("add", ls.NewFunction(func(ls *lua.LState) int {
        a := ls.CheckNumber(1)
        b := ls.CheckNumber(2)
        ls.Push(lua.LNumber(a + b))
        return 1
    }))

    mod.RawSetString("version", lua.LString("1.0.0"))
    ls.Push(mod)
    return 1
}
```

```go
bridge := pkgbridge.New(logger)
mods, err := pkgbridge.LoadFromPackage(mathx.Provider{})
if err != nil {
    log.Fatal(err)
}
bridge.RegisterMany(mods)

app := turbine.New(cfg).WithPkgBridge(bridge)
```

Lua:

```lua
local mathx = require("mathx")

return Response:json({
    sum = mathx.add(2, 3),
    version = mathx.version,
})
```

## Module registration semantics

- `Register` ignores empty names or nil loaders and logs a warning.
- Registering the same name twice replaces the loader; the last registration wins.
- `ApplyToEngine` registers every module with the Lua engine before states are created.
- `Modules()` returns a copy of the registrations.

## Package discovery

`LoadFromPackage` is intentionally explicit rather than scanning the filesystem. A package that wants to expose modules implements `TurbineModules()` and is passed to `LoadFromPackage`. This keeps plugin loading auditable.

## Build and distribution

A bridged package is compiled into the Turbine binary. Consumers import it and register it before `app.Start`. It is not a dynamic `.so`/`.dll` plugin system.

## Related pages

- [Lua runtime](lua-runtime.md)
- [Core and App](core.md)
