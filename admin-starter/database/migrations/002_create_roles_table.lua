return {
    name = "create_roles_table",
    up = function(schema)
        schema:create("roles", function(table)
            table:id()
            table:string("name")
            table:string("slug"):unique()
            table:text("description"):nullable()
            table:timestamps()
        end)
    end,
    down = function(schema)
        schema:drop("roles")
    end
}
