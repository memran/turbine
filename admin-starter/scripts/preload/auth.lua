function requireAuth()
    if not Auth.check() then
        return nil
    end
    return Auth.user()
end

function requireRole(slug)
    if not Auth.hasRole(slug) then
        return false
    end
    return true
end

function currentUser()
    return Auth.user()
end
