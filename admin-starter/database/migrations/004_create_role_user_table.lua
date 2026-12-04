return {
    name = "create_role_user_table",
    up = function(schema)
        schema:create("role_user", function(table)
            table:integer("user_id")
            table:integer("role_id")
        end)
    end,
    down = function(schema)
        schema:drop("role_user")
    end
}
