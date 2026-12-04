-- BenchController — Lua controller benchmark
local BenchController = {}

function BenchController.index()
    return Response:json({
        status = "ok",
        engine = "lua"
    })
end

_G.index = BenchController.index

return BenchController
