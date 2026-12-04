local Roles = {}

function Roles.index()
    local user = Auth.user()
    requirePermission("roles.manage")
    local rows = db.Role:query():select("id", "name", "slug", "description"):orderBy("id", "ASC"):get()

    for _, row in pairs(rows) do
        row.permissions = loadRolePermissions(row.id)
    end

    return View:render("admin/roles.html", {
        user = user,
        roles = rows,
        app_name = "Admin Starter",
        current_page = "roles",
    })
end

_G.roles = Roles.index

return Roles
