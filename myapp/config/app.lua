-- App Configuration

return {
    name = Config.App and Config.App.Name or "turbine",
    env = Config.App and Config.App.Env or "development",
    debug = Config.App and Config.App.Debug or true,
    url = "http://localhost:" .. (Config.App and Config.App.Port or 8080),
    timezone = "UTC",
}
