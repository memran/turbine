local RateLimit = {}

function RateLimit.handle()
    local ip = Request.ip or Request.headers["x-forwarded-for"] or "unknown"
    local key = "ratelimit:" .. ip
    local window = 60
    local max = 10

    local current = Cache.get(key)
    if current == nil then
        Cache.set(key, 1, window)
        return
    end

    if current >= max then
        return Response:status(429):json({
            error = "Too many requests",
            retry_after = window,
        })
    end

    Cache.set(key, current + 1, window)
end

return RateLimit
