-- Migration: create_products_table

return {
    name = "create_products_table",

    up = function(schema)
        schema:create("products", function(table)
            table:id()
            table:string("name")
            table:string("sku"):unique()
            table:text("description"):nullable()
            table:decimal("price", 10, 2)
            table:integer("stock")
            table:float("weight"):nullable()
            table:boolean("is_active"):default(true)
            table:string("category")
            table:text("tags"):nullable()
            table:json("metadata"):nullable()
            table:timestamps()
        end)
    end,

    down = function(schema)
        schema:drop("products")
    end
}
