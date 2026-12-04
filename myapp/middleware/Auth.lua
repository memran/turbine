-- Auth Middleware
-- Usage: Route.get("/dashboard", "Dashboard.index"):middleware("Auth")

local Auth = {}

function Auth.handle()
    local token = Request.headers["authorization"] or Request.headers["Authorization"]
    if not token then
        return Response:status(401):json({ error = "Unauthorized" })
    end
end

return Auth
