-- User Model
-- Table: users

local User = {}

function User.table()
    return "users"
end

function User.fillable()
    return { "name", "email", "password" }
end

function User.hidden()
    return { "password" }
end

function User.rules()
    return {
        name = "required",
        email = "required|email|unique:users",
        password = "required|min:8",
    }
end

return User
