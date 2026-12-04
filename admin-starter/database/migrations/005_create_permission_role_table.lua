return {
    name = "create_permission_role_table",
    up = function(schema)
        schema:create("permission_role", function(table)
            table:integer("permission_id")
            table:integer("role_id")
        end)
    end,
    down = function(schema)
        schema:drop("permission_role")
    end
}
