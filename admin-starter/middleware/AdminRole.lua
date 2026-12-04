local AdminRole = {}

function AdminRole.handle()
    if not Auth.hasRole("admin") then
        return Response:status(403):json({ error = "Forbidden: admin role required" })
    end
end

return AdminRole
