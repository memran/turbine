-- BenchDbController — Database benchmark endpoints
local BenchDbController = {}

local db = require("db")

-- User operations ---------------------------------------------------

function BenchDbController.select()
    local users = db.User.all()
    return Response:json({
        operation = "select_all",
        table = "users",
        count = #users,
        data = users,
        html_example = "/bench/db/select?format=html",
        pongo2_template = "views/users.html",
        pongo2_syntax = [[{% for u in users %} {{ u.name }} {% endfor %}]]
    })
end

-- Pongo2 HTML endpoint (renders views/users.html)
function BenchDbController.users_html()
    local users = db.User.all()
    return View:render("users.html", { users = users })
end

function BenchDbController.find()
    local user = db.User.first()
    if not user then
        return Response:json({ operation = "find_first", found = false })
    end
    return Response:json({
        operation = "find_first",
        found = true,
        data = user
    })
end

function BenchDbController.create()
    local n = math.random(1000000, 9999999)
    local user = db.User.create({
        name = "bench_user_" .. n,
        email = "bench_" .. n .. "@test.com"
    })
    return Response:json({
        operation = "create",
        id = user.id,
        name = user.name,
        email = user.email
    })
end

function BenchDbController.where()
    local user = db.User.first()
    if not user then
        return Response:json({ operation = "where", found = false })
    end
    local results = db.User.where("name", user.name)
    return Response:json({
        operation = "where",
        column = "name",
        value = user.name,
        count = #results,
        data = results
    })
end

function BenchDbController.crud()
    local n = math.random(1000000, 9999999)
    local name = "crud_" .. n
    local email = "crud_" .. n .. "@test.com"

    local created = db.User.create({ name = name, email = email })
    local found = db.User.find(created.id)
    local affected = db.User.update(created.id, { name = name .. "_updated" })
    local updated = db.User.find(created.id)
    local deleted = db.User.delete(created.id)
    local remaining = db.User.all()

    return Response:json({
        operation = "full_crud",
        create = { id = created.id, name = created.name },
        find = { id = found.id, name = found.name },
        update = { rows_affected = affected },
        verify_update = { id = updated.id, name = updated.name },
        delete = { rows_affected = deleted },
        remaining_count = #remaining
    })
end

-- Product operations ------------------------------------------------

function BenchDbController.products_all()
    local products = db.Product.all()
    return Response:json({
        operation = "select_all",
        table = "products",
        count = #products,
        data = products
    })
end

function BenchDbController.products_by_category()
    local first = db.Product.first()
    if not first then
        return Response:json({ operation = "products_by_category", found = false })
    end
    local results = db.Product.where("category", first.category)
    return Response:json({
        operation = "products_by_category",
        category = first.category,
        count = #results,
        data = results
    })
end

function BenchDbController.products_active()
    local results = db.Product.where("is_active", 1)
    return Response:json({
        operation = "products_active",
        count = #results,
        data = results
    })
end

function BenchDbController.products_cheapest()
    local products = db.Product.all()
    table.sort(products, function(a, b) return a.price < b.price end)
    local top = {}
    for i = 1, math.min(5, #products) do
        table.insert(top, products[i])
    end
    return Response:json({
        operation = "products_cheapest",
        count = #top,
        data = top
    })
end

function BenchDbController.products_create()
    local n = math.random(1000000, 9999999)
    local categories = {"Electronics", "Clothing", "Books", "Sports"}
    local product = db.Product.create({
        name = "Bench Product " .. n,
        sku = "BNC-" .. n,
        description = "Auto-generated benchmark product",
        price = math.random(100, 99900) / 100,
        stock = math.random(0, 500),
        weight = math.random(10, 5000) / 100,
        is_active = 1,
        category = categories[math.random(#categories)],
        tags = "benchmark,auto"
    })
    return Response:json({
        operation = "products_create",
        id = product.id,
        name = product.name,
        sku = product.sku,
        price = product.price
    })
end

return BenchDbController
