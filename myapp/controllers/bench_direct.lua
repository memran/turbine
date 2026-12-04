-- BenchDirect — Lua route benchmark
function handle()
    return Response:json({
        status = "ok",
        engine = "lua"
    })
end
