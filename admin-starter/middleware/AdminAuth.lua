local AdminAuth = {}

function AdminAuth.handle()
    if not Auth.check() then
        return Response:redirect("/login")
    end
end

return AdminAuth
