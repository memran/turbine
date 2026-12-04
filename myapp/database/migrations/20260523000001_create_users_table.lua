-- Migration: create_users_table

return {
    name = "create_users_table",

    up = function(schema)
        schema:create("users", function(table)
            table:id()
            table:string("name")
            table:string("email"):unique()
            table:string("password")
            table:boolean("active"):default(true)
            table:timestamps()
        end)
    end,

    down = function(schema)
        schema:drop("users")
    end
}
