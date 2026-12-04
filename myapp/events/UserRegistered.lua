return {
    event = "user.registered",
    description = "Send welcome email to newly registered users",
    handle = function(payload)
        Log.info("Sending welcome email to " .. payload.email)
    end
}
