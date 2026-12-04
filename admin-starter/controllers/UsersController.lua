local Users = {}

local function viewUser(user)
    user.roles = loadUserRoles(user.id)
    if user.active == 1 or user.active == true then
        user.active = true
    else
        user.active = false
    end
    return user
end

function Users.index()
    local user = loadAuthUser()
    requirePermission("users.read")

    local page = tonumber(Request:query("page")) or 1
    local perPage = 15
    local filters = userFiltersFromRequest()
    local qp = buildUserQuery(filters)
    local result = paginate(qp, page, perPage)

    for _, row in pairs(result.data) do
        viewUser(row)
    end

    local all_roles = db.Role:query():select("id", "name", "slug"):orderBy("name", "ASC"):get()

    return View:render("admin/users.html", {
        user = user,
        users = result.data,
        pagination = result,
        filters = filters,
        query_string = userListQueryString(filters, {}),
        all_roles = all_roles,
        can_create = hasPermission("users.create"),
        can_update = hasPermission("users.update"),
        can_delete = hasPermission("users.delete"),
        created = Request:query("created"),
        deleted = Request:query("deleted"),
        app_name = "Admin Starter",
        current_page = "users",
    })
end

function Users.create()
    local user = loadAuthUser()
    requirePermission("users.create")

    local all_roles = db.Role:query():select("id", "name", "slug"):orderBy("name", "ASC"):get()

    return View:render("admin/create_user.html", {
        user = user,
        roles = all_roles,
        error = Request:query("error"),
        app_name = "Admin Starter",
        current_page = "users",
    })
end

function Users.store()
    local user = loadAuthUser()
    requirePermission("users.create")

    local name = Request:input("name")
    local email = Request:input("email")
    local password = Request:input("password")
    local active = Request:input("active") == "1"

    if not name or name == "" or not email or email == "" or not password or password == "" then
        return Response:redirect("/admin/users/create?error=Name%2C+email%2C+and+password+are+required")
    end

    local existing = db.User:query():where("email", email):first()
    if existing then
        return Response:redirect("/admin/users/create?error=Email+already+in+use")
    end

    local hash, hashErr = Auth.hashPassword(password)
    if not hash then
        return Response:redirect("/admin/users/create?error=" .. (hashErr or "Failed+to+hash+password"))
    end

    local created = db.User.create({
        name = name,
        email = email,
        password = hash,
        active = active,
    })

    local all_roles = db.Role:query():select("id", "name", "slug"):get()
    local roleIds = collectRoleIds(all_roles)
    if #roleIds == 0 then
        local defaultRole = db.Role:query():where("slug", "user"):first()
        if defaultRole then
            roleIds = { defaultRole.id }
        end
    end
    syncUserRoles(created.id, roleIds)

    return Response:redirect("/admin/users?created=1")
end

function Users.edit()
    local user = loadAuthUser()
    requirePermission("users.read")
    local id = tonumber(Request:param("id"))
    local target = db.User.find(id)
    if not target then
        return Response:redirect("/admin/users")
    end

    viewUser(target)

    local role_slugs = {}
    local rows = loadUserRoles(id)
    for _, slug in pairs(rows) do
        role_slugs[slug] = true
    end

    local all_roles = db.Role:query():select("id", "name", "slug"):orderBy("id", "ASC"):get()
    target.role_ids = {}
    for _, r in pairs(all_roles) do
        if role_slugs[r.slug] then
            table.insert(target.role_ids, r.id)
        end
    end

    return View:render("admin/edit_user.html", {
        user = user,
        target_user = target,
        roles = all_roles,
        can_update = hasPermission("users.update"),
        can_delete = hasPermission("users.delete"),
        is_self = tonumber(user.id) == id,
        app_name = "Admin Starter",
        current_page = "users",
        saved = Request:query("saved"),
        error = Request:query("error"),
    })
end

function Users.update()
    local user = loadAuthUser()
    requirePermission("users.update")
    local id = tonumber(Request:param("id"))
    local target = db.User.find(id)
    if not target then
        return Response:redirect("/admin/users")
    end

    local name = Request:input("name")
    local email = Request:input("email")
    local password = Request:input("password")
    local active = Request:input("active") == "1"

    local emailTaken = db.User:query():where("email", email):first()
    if emailTaken and tonumber(emailTaken.id) ~= id then
        return Response:redirect("/admin/users/" .. id .. "/edit?error=Email+already+in+use")
    end

    local data = { name = name, email = email, active = active }

    if password and password ~= "" then
        local hash, hashErr = Auth.hashPassword(password)
        if not hash then
            return Response:redirect("/admin/users/" .. id .. "/edit?error=" .. (hashErr or "Failed+to+hash+password"))
        end
        data.password = hash
    end

    db.User.update(id, data)

    local all_roles = db.Role:query():select("id", "name", "slug"):get()
    syncUserRoles(id, collectRoleIds(all_roles))

    return Response:redirect("/admin/users/" .. id .. "/edit?saved=1")
end

function Users.destroy()
    local user = loadAuthUser()
    requirePermission("users.delete")
    local id = tonumber(Request:param("id"))

    if tonumber(user.id) == id then
        return Response:redirect("/admin/users/" .. id .. "/edit?error=You+cannot+delete+your+own+account")
    end

    local target = db.User.find(id)
    if not target then
        return Response:redirect("/admin/users")
    end

    db.raw("DELETE FROM role_user WHERE user_id = ?", id)
    db.User:query():where("id", id):delete()

    return Response:redirect("/admin/users?deleted=1")
end

_G.users = Users.index
_G.create_user = Users.create
_G.store_user = Users.store
_G.edit_user = Users.edit
_G.update_user = Users.update
_G.destroy_user = Users.destroy

return Users
