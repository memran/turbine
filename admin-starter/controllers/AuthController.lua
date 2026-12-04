local Ctrl = {}

function Ctrl.login_page()
    return View:render("auth/login.html", {
        app_name = "Admin Starter",
        error = Request:query("error"),
        registered = Request:query("registered"),
    })
end

function Ctrl.login()
    local email = Request:input("email")
    local password = Request:input("password")
    if Auth.attempt(email, password) then
        return Response:redirect("/admin")
    end
    return Response:redirect("/login?error=Invalid+email+or+password")
end

function Ctrl.register_page()
    return View:render("auth/register.html", {
        app_name = "Admin Starter",
        error = Request:query("error"),
    })
end

function Ctrl.register()
    local name = Request:input("name")
    local email = Request:input("email")
    local password = Request:input("password")
    local ok, err = Auth.register(name, email, password)
    if ok then
        return Response:redirect("/login?registered=1")
    end
    return Response:redirect("/register?error=" .. err)
end

function Ctrl.logout()
    Auth.logout()
    return Response:redirect("/login")
end

_G.login_page = Ctrl.login_page
_G.login = Ctrl.login
_G.register_page = Ctrl.register_page
_G.register = Ctrl.register
_G.logout = Ctrl.logout

return Ctrl
