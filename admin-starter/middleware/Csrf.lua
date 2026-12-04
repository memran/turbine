local function generateToken()
    local token = Session:get("csrf_token")
    if token then return token end
    token = Crypto.random_hex(16)
    Session:set("csrf_token", token)
    return token
end

return {
    handle = function()
        local method = Request.method
        if method == "GET" or method == "HEAD" or method == "OPTIONS" then
            generateToken()
            return
        end

        local token = Request:input("_token")
        if token == nil or token == "" then
            token = Request.headers["X-CSRF-TOKEN"]
        end
        if not token then
            return Response:status(403):html("Missing CSRF token")
        end

        local expected = Session:get("csrf_token")
        if not expected or token ~= expected then
            return Response:status(403):html("Invalid CSRF token")
        end
    end
}
