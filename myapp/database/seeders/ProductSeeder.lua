-- ProductSeeder — seeds 50 randomized products
return {
    run = function()
        local categories = {
            "Electronics", "Clothing", "Books", "Home & Garden",
            "Sports", "Toys", "Food & Drinks", "Beauty"
        }

        local prefixes = {
            "Premium", "Pro", "Ultra", "Classic", "Modern",
            "Eco", "Smart", "Deluxe", "Essential", "Organic"
        }

        local nouns = {
            "Widget", "Gadget", "Device", "Tool", "Kit",
            "Pack", "Set", "Bundle", "Collection", "System",
            "Speaker", "Headphones", "Controller", "Sensor", "Hub",
            "Blender", "Kettle", "Lamp", "Chair", "Mat"
        }

        local adjectives = {
            "Wireless", "Portable", "Rechargeable", "Foldable",
            "Waterproof", "Lightweight", "Ergonomic", "Adjustable",
            "Digital", "Analog", "Compact", "Heavy-Duty"
        }

        local function pick(arr)
            return arr[math.random(#arr)]
        end

        local function random_sku()
            local letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
            local sku = ""
            for i = 1, 3 do
                sku = sku .. letters:sub(math.random(#letters), math.random(#letters))
            end
            sku = sku .. "-" .. math.random(10000, 99999)
            return sku
        end

        local function random_tags()
            local pool = {"new", "sale", "trending", "bestseller", "clearance", "limited", "eco", "premium"}
            local n = math.random(1, 4)
            local tags = {}
            for i = 1, n do
                table.insert(tags, pick(pool))
            end
            return table.concat(tags, ",")
        end

        local function clamp(v, lo, hi)
            if v < lo then return lo end
            if v > hi then return hi end
            return v
        end

        for i = 1, 50 do
            local name = pick(prefixes) .. " " .. pick(nouns)
            local sku = random_sku()
            local price = math.random(99, 49999) / 100
            local stock = math.random(0, 500)
            local weight = math.random(10, 5000) / 100
            local is_active = math.random() > 0.15
            local category = pick(categories)
            local tags = random_tags()

            execute([[
                INSERT OR IGNORE INTO products
                    (name, sku, description, price, stock, weight, is_active, category, tags, created_at, updated_at)
                VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, datetime('now', '-' || ? || ' days'), datetime('now'))
            ]],
                name,
                sku,
                "The " .. name .. " is a high-quality " .. category:lower() .. " product. " ..
                    "Features include " .. pick(adjectives):lower() .. " design and durable construction.",
                price,
                stock,
                weight,
                is_active and 1 or 0,
                category,
                tags,
                clamp(math.random(-365, -1), -365, -1) * -1
            )
        end

        print("ProductSeeder: 50 products seeded")
    end
}
