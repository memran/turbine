return {
    name = "create_permissions_table",
    up = function(schema)
        schema:create("permissions", function(table)
            table:id()
            table:string("name")
            table:string("slug"):unique()
            table:text("description"):nullable()
            table:timestamps()
        end)
    end,
    down = function(schema)
        schema:drop("permissions")
    end
}
