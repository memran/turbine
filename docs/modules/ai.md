# AI Gateway

The AI module provides an OpenAI-compatible client for OpenAI, Anthropic, Ollama, and compatible gateways.

## Lua API

```lua
local answer = Ai.prompt(
    "You are a concise assistant.",
    "What is Turbine?"
)
```

```lua
local response = Ai.chat({
    { role = "system", content = "You are a helpful assistant." },
    { role = "user", content = "Explain the Go/Lua boundary." },
}, {
    temperature = 0.7,
    max_tokens = 300,
    model = "gpt-4",
})

local reply = response.choices[1].message.content
local tokens = response.usage.total_tokens
```

| Method | Returns | Description |
|---|---|---|
| `Ai.prompt(system, user)` | string | Convenience wrapper for one user message. |
| `Ai.chat(messages, opts)` | table | Chat completion with provider options. |

`Ai.chat` returns:

```lua
{
    id = "...",
    object = "chat.completion",
    created = 1700000000,
    model = "gpt-4",
    choices = {
        {
            index = 1,
            message = { role = "assistant", content = "..." },
            finish_reason = "stop",
        },
    },
    usage = {
        prompt_tokens = 20,
        completion_tokens = 80,
        total_tokens = 100,
    },
}
```

Options: `temperature`, `max_tokens`, `model`, `stream` (accepted by the Go API; the Lua response is not streamed as a chunked callback).

Errors raise a Lua error. Wrap calls in `pcall` if the UI should handle provider failures gracefully:

```lua
local ok, result = pcall(Ai.prompt, "You are helpful.", "Hello")
if not ok then
    Log.error("ai request failed", { error = tostring(result) })
    return Response:status(502):json({ error = "AI provider unavailable" })
end
```

## Configuration

```yaml
ai:
  provider: openai       # openai, anthropic, ollama
  api_key: sk-...
  base_url: ""           # optional custom OpenAI-compatible base URL
  model: gpt-4
```

Provider examples:

```yaml
ai:
  provider: anthropic
  api_key: sk-ant-...
  model: claude-3-opus
```

```yaml
ai:
  provider: ollama
  base_url: http://localhost:11434/v1
  model: llama3
```

## Go API

```go
import "github.com/memran/turbine/turbine/ai"

gw := ai.New("openai", os.Getenv("OPENAI_API_KEY"), "", "gpt-4")

answer, err := gw.Prompt(
    "You are a helpful assistant.",
    "What is Go?",
)

resp, err := gw.Chat([]ai.Message{
    {Role: "system", Content: "You are a helpful assistant."},
    {Role: "user", Content: "Explain goroutines."},
},
    ai.WithTemperature(0.7),
    ai.WithMaxTokens(512),
    ai.WithModel("gpt-4"),
)
```

## Operational notes

- Requests use a 60-second timeout in the gateway.
- Keep prompts and responses out of logs unless you have a redaction policy.
- Provider errors propagate as Lua errors; return a deliberate HTTP status in the controller.
- `Ai` is an empty table when no provider is configured; guard calls or configure `ai.provider`.

## Related pages

- [AI gateway deep dive](../developer-guide/ai-gateway.md)
- [Configuration](config.md)
