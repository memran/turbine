-- Database Configuration

return {
    default = Config.Database and Config.Database.Driver or "sqlite",
    connections = {
        sqlite = {
            driver = "sqlite",
            -- Database.DSN is redacted from Config; keep the app's local file.
            database = "myapp.db",
        },
    },
}
