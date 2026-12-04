return Command.define({
    name = "greet",
    description = "Greet a user interactively",
    handle = function(ctx)
        local name = ctx.name or Console.ask("Your name")
        local age = ctx.age or Console.ask("Your age")

        Console.success("Hello, " .. name .. "!")

        return {
            success = true,
            name = name,
            age = age
        }
    end
})
