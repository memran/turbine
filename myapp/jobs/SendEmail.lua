local SendEmail = {}

function SendEmail.queue()
    return "default"
end

function SendEmail.maxAttempts()
    return 3
end

function SendEmail.handle(payload)
    Log.info("Sending email", {
        to = payload.to,
        subject = payload.subject,
        template = payload.template
    })
end

return SendEmail
