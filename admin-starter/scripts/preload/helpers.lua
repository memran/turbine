function isActivePage(current, expected)
    if current == expected then
        return "bg-gray-700"
    end
    return ""
end

function flash(key)
    local val = Session:get("flash_" .. key)
    if val then
        Session:forget("flash_" .. key)
    end
    return val
end

function setFlash(key, value)
    Session:set("flash_" .. key, value)
end

function plural(n, singular, plural)
    if n == 1 then return singular end
    return plural or (singular .. "s")
end

function paginate(source, page, perPage)
    page = math.max(tonumber(page) or 1, 1)
    perPage = math.max(tonumber(perPage) or 20, 1)
    local total
    local data
    if type(source) == "table" and source.count then
        total = source:count()
        data = source:offset((page - 1) * perPage):limit(perPage):get()
    else
        total = #source
        data = source
    end
    return {
        data = data,
        total = total,
        page = page,
        perPage = perPage,
        lastPage = math.ceil(total / perPage),
    }
end

function loadAuthUser()
    local sessionUser = Auth.user()
    if not sessionUser then
        return nil
    end
    local id = tonumber(sessionUser.id)
    if not id then
        return sessionUser
    end
    local record = db.User.find(id)
    if not record then
        return sessionUser
    end
    record.roles = loadUserRoles(id)
    return record
end

function hasPermission(slug)
    local user = Auth.user()
    if not user then
        return false
    end
    local roles = user.roles or {}
    for _, roleSlug in pairs(roles) do
        local perms = loadRolePermissions(getRoleId(roleSlug))
        for _, p in pairs(perms) do
            if p == slug then
                return true
            end
        end
    end
    return false
end

function syncUserRoles(userId, roleIds)
    db.raw("DELETE FROM role_user WHERE user_id = ?", tonumber(userId))
    for _, roleId in pairs(roleIds) do
        local rid = tonumber(roleId)
        if rid then
            db.raw("INSERT INTO role_user (user_id, role_id) VALUES (?, ?)", tonumber(userId), rid)
        end
    end
end

function collectRoleIds(allRoles)
    local ids = {}
    for _, role in pairs(allRoles) do
        if Request:input("role_" .. role.id) == "1" then
            table.insert(ids, role.id)
        end
    end
    return ids
end

function userFiltersFromRequest()
    return {
        q = Request:query("q") or "",
        role = Request:query("role") or "",
        status = Request:query("status") or "",
        sort = Request:query("sort") or "id",
        dir = Request:query("dir") or "desc",
    }
end

function buildUserQuery(filters)
    local qp = db.User:query()
    local allowedSort = { id = true, name = true, email = true, created_at = true }
    local sortCol = allowedSort[filters.sort] and filters.sort or "id"
    local sortDir = filters.dir == "asc" and "ASC" or "DESC"

    if filters.q and filters.q ~= "" then
        local pattern = "%" .. filters.q:gsub("%%", "%%%%") .. "%"
        local rows = db.raw(
            "SELECT id FROM users WHERE name LIKE ? OR email LIKE ?",
            pattern,
            pattern
        )
        local ids = {}
        for _, row in pairs(rows) do
            table.insert(ids, row.id)
        end
        if #ids == 0 then
            qp = qp:where("id", -1)
        else
            qp = qp:whereIn("id", ids)
        end
    end

    if filters.role and filters.role ~= "" then
        local role = db.Role:query():where("slug", filters.role):first()
        if role then
            local memberRows = db.raw("SELECT user_id FROM role_user WHERE role_id = ?", role.id)
            local memberIds = {}
            for _, row in pairs(memberRows) do
                table.insert(memberIds, row.user_id)
            end
            if #memberIds == 0 then
                qp = qp:where("id", -1)
            else
                qp = qp:whereIn("id", memberIds)
            end
        end
    end

    if filters.status == "active" then
        qp = qp:where("active", 1)
    elseif filters.status == "inactive" then
        qp = qp:where("active", 0)
    end

    qp = qp:orderBy(sortCol, sortDir)
    return qp
end

function userListQueryString(filters, overrides)
    local keys = { "q", "role", "status", "sort", "dir" }
    local parts = {}
    for _, key in ipairs(keys) do
        local val = overrides[key] ~= nil and overrides[key] or filters[key]
        if val and val ~= "" then
            table.insert(parts, key .. "=" .. tostring(val):gsub(" ", "+"))
        end
    end
    return table.concat(parts, "&")
end

function loadUserRoles(userId)
    local rows = db.raw("SELECT r.slug FROM roles r JOIN role_user ru ON ru.role_id = r.id WHERE ru.user_id = ?", tostring(userId))
    local roles = {}
    for _, rr in pairs(rows) do
        table.insert(roles, rr.slug)
    end
    return roles
end

function loadRolePermissions(roleId)
    local rows = db.raw("SELECT p.slug FROM permissions p JOIN permission_role pr ON pr.permission_id = p.id WHERE pr.role_id = ?", tostring(roleId))
    local perms = {}
    for _, pr in pairs(rows) do
        table.insert(perms, pr.slug)
    end
    return perms
end

function requirePermission(slug)
    local user = Auth.user()
    if not user then
        error("Unauthenticated")
    end
    local roles = user.roles or {}
    for _, roleSlug in pairs(roles) do
        local perms = loadRolePermissions(getRoleId(roleSlug))
        for _, p in pairs(perms) do
            if p == slug then return true end
        end
    end
    error("Forbidden: " .. slug)
end

function getRoleId(slug)
    local role = db.Role:query():select("id"):where("slug", slug):first()
    return role and role.id or nil
end

function csrf_token()
    local token = Session:get("csrf_token")
    if not token then
        token = Crypto.random_hex(16)
        Session:set("csrf_token", token)
    end
    return '<input type="hidden" name="_token" value="' .. token .. '" />'
end

function csrf_meta()
    local token = Session:get("csrf_token")
    if not token then
        token = Crypto.random_hex(16)
        Session:set("csrf_token", token)
    end
    return '<meta name="csrf-token" content="' .. token .. '" />'
end
