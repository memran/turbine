# Email

The email module sends HTML email over SMTP. It is exposed to Lua through `Mail`.

## Lua API

### Table form

```lua
Mail.send({
    to = { "alice@example.com", "bob@example.com" },
    cc = { "manager@example.com" },
    bcc = { "archive@example.com" },
    subject = "Welcome to Turbine",
    body = "<h1>Welcome!</h1><p>Your account is ready.</p>",
})
```

`to` may be a string or a table. `cc` and `bcc` are optional tables.

### Fluent form

```lua
Mail.to("alice@example.com")
    .subject("Welcome")
    .body("<h1>Hello</h1>")
    .send()
```

`Mail.send` raises a Lua error when SMTP delivery fails.

## Configuration

```yaml
email:
  host: smtp.example.com
  port: 587
  username: apikey
  password: secret
  from: "Turbine <no-reply@example.com>"
```

`Email.Password` is omitted from the Lua `Config` global.

## Go API

```go
import "github.com/memran/turbine/turbine/email"

client := email.New(email.Config{
    Host:     "smtp.example.com",
    Port:     587,
    Username: "apikey",
    Password: os.Getenv("SMTP_PASSWORD"),
    From:     "no-reply@example.com",
    Timeout:  30 * time.Second,
})

err := client.Send(email.Message{
    To:      []string{"alice@example.com"},
    Cc:      []string{"manager@example.com"},
    Bcc:     []string{"archive@example.com"},
    Subject: "Welcome",
    Body:    "<h1>Welcome!</h1>",
})
```

## Behavior notes

- The message body is sent as `text/html; charset=UTF-8`.
- STARTTLS is used automatically when the server advertises it.
- Authentication is used when a username or password is configured.
- The client has a 30-second timeout by default.
- There is no attachment API in this release.
- Prefer queueing email delivery so SMTP latency does not block the request:

```lua
Queue.push("send_email", {
    to = user.email,
    subject = "Welcome",
})
```

## Related pages

- [Queue](queue.md)
- [Configuration](config.md)
