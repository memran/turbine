local Admin = {}

function Admin.dashboard()
    local user = loadAuthUser()
    local users = db.User:query():select("id", "name", "email", "created_at"):orderBy("id", "DESC"):limit(10):get()
    local total_users = db.User.count()
    local total_roles = db.Role.count()
    local new_today = db.raw("SELECT COUNT(*) as cnt FROM users WHERE date(created_at) = date('now')")
    local total_admins = db.raw("SELECT COUNT(*) as cnt FROM role_user WHERE role_id = 1")

    for _, row in pairs(users) do
        row.roles = loadUserRoles(row.id)
    end

    return View:render("admin/dashboard.html", {
        user = user,
        users = users,
        app_name = "Admin Starter",
        current_page = "dashboard",
        stats = {
            total_users = total_users,
            total_roles = total_roles,
            new_today = new_today[1].cnt,
            total_admins = total_admins[1].cnt,
        }
    })
end

_G.dashboard = Admin.dashboard

return Admin
