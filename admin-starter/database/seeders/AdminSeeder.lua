return {
    run = function()
        execute("DELETE FROM settings")
        execute("DELETE FROM permission_role")
        execute("DELETE FROM role_user")
        execute("DELETE FROM permissions")
        execute("DELETE FROM roles")
        execute("DELETE FROM users")

        execute("INSERT INTO roles (id, name, slug, description) VALUES (?, ?, ?, ?)", 1, "Admin", "admin", "Full system access")
        execute("INSERT INTO roles (id, name, slug, description) VALUES (?, ?, ?, ?)", 2, "Editor", "editor", "Can manage content")
        execute("INSERT INTO roles (id, name, slug, description) VALUES (?, ?, ?, ?)", 3, "User", "user", "Basic access")

        execute("INSERT INTO permissions (id, name, slug, description) VALUES (?, ?, ?, ?)", 1, "View Users", "users.read", "Can view user list")
        execute("INSERT INTO permissions (id, name, slug, description) VALUES (?, ?, ?, ?)", 2, "Create Users", "users.create", "Can create users")
        execute("INSERT INTO permissions (id, name, slug, description) VALUES (?, ?, ?, ?)", 3, "Edit Users", "users.update", "Can edit users")
        execute("INSERT INTO permissions (id, name, slug, description) VALUES (?, ?, ?, ?)", 4, "Delete Users", "users.delete", "Can delete users")
        execute("INSERT INTO permissions (id, name, slug, description) VALUES (?, ?, ?, ?)", 5, "Manage Roles", "roles.manage", "Can manage roles")
        execute("INSERT INTO permissions (id, name, slug, description) VALUES (?, ?, ?, ?)", 6, "Manage Settings", "settings.manage", "Can manage settings")

        for pid = 1, 6 do
            execute("INSERT INTO permission_role (permission_id, role_id) VALUES (?, ?)", pid, 1)
        end
        execute("INSERT INTO permission_role (permission_id, role_id) VALUES (?, ?)", 1, 2)

        execute("INSERT INTO users (id, name, email, password) VALUES (?, ?, ?, ?)", 1, "Admin", "admin@admin.com", "$2a$10$t6JKDE9z3WpsUwcrR6UKnO50k86ET23qv4tpXa/I.mkdpoCD9Ayqu")
        execute("INSERT INTO role_user (user_id, role_id) VALUES (?, ?)", 1, 1)

        execute("INSERT INTO settings (key, value) VALUES (?, ?)", "app_name", "Admin Starter")
        execute("INSERT INTO settings (key, value) VALUES (?, ?)", "app_description", "A Turbine Framework admin panel")
    end
}
