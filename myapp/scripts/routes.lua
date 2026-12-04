-- Route Definitions
Route.get("/", function()
    return View:render("welcome.html", {
        app_name = "Turbine Framework",
        version = "dev",
    })
end)
Route.get("/home", "HomeController.index")
Route.get("/bench/lua", "bench_direct.handle")
Route.get("/bench/lua-controller", "BenchController.index")
Route.get("/bench", function()
    return Response:json({ status = "ok", engine = "lua" })
end)

Route.get("/hello/{name}", function()
   local name = Request:param("name")
    return Response:json({ name = name })
end)

Route.get("/user/{id}", function()
    local id = Request:number("id")
    return Response:json({ id = id })
end)


Route.get("/about/", function()
    return View:render("home.html", {
        title = "Home Page",
        message = "Welcome to the Home Page!"
    })
end)

Route.get("/session/set", function()
    Session.set("test_key", "hello_session")
    Session.set("count", 42)
    return Response:json({ message = "session data set" })
end)

Route.get("/session/get", function()
    local val = Session.get("test_key", "not_found")
    local count = Session.get("count", 0)
    local exists = Session.exists()
    local token = Session.token()
    local user = Session.user()
    return Response:json({
        test_key = val,
        count = count,
        session_exists = exists,
        has_token = token ~= "",
        user = user,
    })
end)

Route.get("/session/cookie", function()
    Response:set_cookie("my_cookie", "lua_value", { max_age = 3600, path = "/" })
    return Response:json({ cookie_set = true })
end)

-- DB benchmark endpoints
Route.get("/bench/db/select", "BenchDbController.select")
Route.get("/bench/db/users", "BenchDbController.users_html")
Route.get("/bench/db/find", "BenchDbController.find")
Route.get("/bench/db/create", "BenchDbController.create")
Route.get("/bench/db/where", "BenchDbController.where")
Route.get("/bench/db/crud", "BenchDbController.crud")
Route.get("/bench/db/products", "BenchDbController.products_all")
Route.get("/bench/db/products/by-category", "BenchDbController.products_by_category")
Route.get("/bench/db/products/active", "BenchDbController.products_active")
Route.get("/bench/db/products/cheapest", "BenchDbController.products_cheapest")
Route.get("/bench/db/products/create", "BenchDbController.products_create")

Route.get("/mail/send", function()
    Mail.send({
        to = { "user@example.com" },
        subject = "Hello from Turbine",
        body = "<h1>Welcome!</h1><p>This is an HTML email.</p>"
    })
    return Response:json({ sent = true })
end)

Route.get("/http/get", function()
    local resp = Http.get("https://jsonplaceholder.typicode.com/todos/1")
    return Response:json(resp:json())
end)

Route.get("/cache/test", function()
    Cache.set("greeting", "Hello from Cache!", 60)
    Cache.set("user_count", 42, 3600)
    Cache.set("config", { theme = "dark", lang = "en" }, 300)

    local greeting = Cache.get("greeting")
    local count = Cache.get("user_count")
    local hasTheme = Cache.has("theme")
    local config = Cache.get("config")
    local pulled = Cache.pull("user_count")
    local afterPull = Cache.get("user_count")

    return Response:json({
        greeting = greeting,
        user_count = count,
        has_theme = hasTheme,
        config = config,
        pulled = pulled,
        after_pull = afterPull,
    })
end)

Route.get("/http/post", function()
    local resp = Http.post("https://jsonplaceholder.typicode.com/todos", {
        json = { title = "test", completed = false },
        headers = { ["Content-Type"] = "application/json" },
        timeout = 10,
    })
    return Response:json({
        status = resp.status,
        data = resp:json()
    })
end)

Route.get("/mail/fluent", function()
    Mail.to("user@example.com")
        .subject("Hello")
        .body("<h1>Hi</h1>")
        .send()
    return Response:json({ sent = true })
end)

Route.get("/ai/prompt", function()
    local result = Ai.prompt("You are a helpful assistant", "What is 2+2?")
    return Response:json({ answer = result })
end)

Route.get("/ai/chat", function()
    local resp = Ai.chat({
        { role = "system", content = "You are a helpful assistant" },
        { role = "user", content = "Explain what Turbine is in one sentence" }
    }, {
        temperature = 0.7,
        max_tokens = 100
    })
    return Response:json(resp)
end)

Route.get("/queue/push", function()
    Queue.push("SendEmail", {
        to = "user@example.com",
        subject = "Hello from NATS!",
        template = "welcome"
    })
    return Response:json({ queued = true })
end)

-- DB diagnostic endpoints
Route.get("/bench/db/ping", "BenchDbDiagController.ping")
Route.get("/bench/db/raw", "BenchDbDiagController.raw")
Route.get("/bench/db/query", "BenchDbDiagController.query")
Route.get("/bench/db/lua", "BenchDbDiagController.luaonly")
Route.get("/bench/db/json", "BenchDbDiagController.json")

-- Route groups with middleware
Route.group("Logger", function(r)
    r:get("/admin/health", function()
        return Response:json({ status = "ok" })
    end)
end)

Route.group("RateLimit", function(r)
    r:get("/api/users", function()
        return Response:json({ users = { "alice", "bob" } })
    end)
    r:get("/api/posts", function()
        return Response:json({ posts = { "post1", "post2" } })
    end)
end)

Route.group("Auth", "RateLimit", function(r)
    r:get("/admin/dashboard", function()
        return Response:json({ message = "Welcome to admin dashboard" })
    end)
    r:get("/admin/settings", function()
        return Response:json({ message = "Admin settings" })
    end)
end)

Route.group("Auth", "RateLimit", function(r)
	r:get("/api/protected", function()
		return Response:json({ secret = "classified" })
	end)
end)

-- Auth pages
Route.get("/login", function()
	local registered = Request:query("registered")
	return View:render("login.html", {
		error = Request:query("error"),
		registered = registered
	})
end)

Route.post("/login", function()
	local email = Request:input("email")
	local password = Request:input("password")
	if Auth.attempt(email, password) then
		return Response:redirect("/dashboard")
	end
	return Response:redirect("/login?error=Invalid+email+or+password")
end)

Route.get("/register", function()
	return View:render("register.html", { error = Request:query("error") })
end)

Route.post("/register", function()
	local name = Request:input("name")
	local email = Request:input("email")
	local password = Request:input("password")
	local ok, err = Auth.register(name, email, password)
	if ok then
		return Response:redirect("/login?registered=1")
	end
	return Response:redirect("/register?error=" .. err)
end)

Route.get("/dashboard", function()
	if not Auth.check() then
		return Response:redirect("/login")
	end
	local user = Auth.user()
	return View:render("dashboard.html", { user = user })
end)

Route.post("/logout", function()
	Auth.logout()
	return Response:redirect("/login")
end)
