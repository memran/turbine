local Logger = {}

function Logger.handle()
    Log.info("Incoming request", {
        method = Request.method,
        path = Request.path,
        ip = Request.ip or Request.headers["x-forwarded-for"],
        query = Request.query_string or "",
    })
end

return Logger
