-- UserSeeder — seeds sample user data
return {
    run = function()
        local users = {
            { "Alice Johnson", "alice@example.com" },
            { "Bob Smith", "bob@example.com" },
            { "Charlie Brown", "charlie@example.com" },
            { "Diana Prince", "diana@example.com" },
            { "Eve Adams", "eve@example.com" },
            { "Frank Castle", "frank@example.com" },
            { "Grace Hopper", "grace@example.com" },
            { "Henry Ford", "henry@example.com" },
            { "Irene Adler", "irene@example.com" },
            { "Jack Sparrow", "jack@example.com" },
        }

        for _, u in ipairs(users) do
            execute(
                "INSERT OR IGNORE INTO users (name, email, password, active, created_at, updated_at) VALUES (?, ?, ?, 1, datetime('now'), datetime('now'))",
                u[1], u[2], "$2a$10$defaultHashedPasswordForSeeder"
            )
        end

        print("UserSeeder: " .. #users .. " users seeded")
    end
}
