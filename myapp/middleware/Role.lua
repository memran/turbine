local Role = {}

function Role.handle()
    local user = Auth.user()
    if not user then
        return Response:status(401):json({ error = "Authentication required" })
    end

    local required = Request:param("_role") or "user"
    local userRole = user.role or "user"

    local roles = { admin = 3, editor = 2, user = 1 }
    if (roles[userRole] or 0) < (roles[required] or 0) then
        return Response:status(403):json({
            error = "Insufficient permissions",
            required = required,
            your_role = userRole,
        })
    end
end

return Role
