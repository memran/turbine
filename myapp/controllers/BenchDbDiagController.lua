-- BenchDbDiagController — DB diagnostic endpoints to isolate bottlenecks
local BenchDbDiagController = {}
local db = require("db")

-- Layer 1: DB ping only (minimal Lua bridge + connection round-trip)
function BenchDbDiagController.ping()
    db.raw("SELECT 1")
    return Response:json({ status = "ok", engine = "lua" })
end

-- Layer 2: Raw SQL select (row scanning + Lua table construction)
function BenchDbDiagController.raw()
    local rows = db.raw("SELECT id, name, email, active FROM users LIMIT 10")
    return Response:json({ count = #rows })
end

-- Layer 3: Query builder (QueryBuilder + stmt cache + rowsToTable)
function BenchDbDiagController.query()
    local users = db.User.all()
    return Response:json({ count = #users })
end

-- Layer 4: Lua table access only (no JSON serialization of the table)
function BenchDbDiagController.luaonly()
    local users = db.User.all()
    return Response:text(tostring(#users))
end

-- Layer 5: Full JSON pipeline (identical to existing /bench/db/select)
function BenchDbDiagController.json()
    local users = db.User.all()
    return Response:json({
        operation = "select_all",
        table = "users",
        count = #users,
        data = users
    })
end

return BenchDbDiagController
