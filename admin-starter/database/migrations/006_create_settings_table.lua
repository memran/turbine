return {
    name = "create_settings_table",
    up = function(schema)
        schema:create("settings", function(table)
            table:id()
            table:string("key"):unique()
            table:text("value")
            table:timestamps()
        end)
    end,
    down = function(schema)
        schema:drop("settings")
    end
}
