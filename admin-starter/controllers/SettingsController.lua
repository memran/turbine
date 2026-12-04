local Settings = {}

function Settings.index()
    local user = Auth.user()
    requirePermission("settings.manage")
    local rows = db.Setting.all()
    local settings = { app_name = "", app_description = "" }
    for _, row in pairs(rows) do
        settings[row.key] = row.value
    end

    return View:render("admin/settings.html", {
        user = user,
        settings = settings,
        app_name = "Admin Starter",
        current_page = "settings",
        saved = Request:query("saved"),
    })
end

function Settings.update()
    local user = Auth.user()
    requirePermission("settings.manage")
    local app_name = Request:input("app_name")
    local app_description = Request:input("app_description")

    db.Setting:query():where("key", "app_name"):update({ value = app_name })
    db.Setting:query():where("key", "app_description"):update({ value = app_description })

    return Response:redirect("/admin/settings?saved=1")
end

_G.settings = Settings.index
_G.update_settings = Settings.update

return Settings
