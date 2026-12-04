return {
    event = "audit.log",
    description = "Log all audit events for compliance",
    handle = function(payload)
        Log.info("AUDIT", {
            action = payload.action,
            actor = payload.actor,
            target = payload.target,
            timestamp = os.date("!%Y-%m-%dT%H:%M:%SZ")
        })
    end
}
