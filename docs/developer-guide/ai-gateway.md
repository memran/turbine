# AI Gateway

OpenAI-compatible API client supporting OpenAI, Anthropic, and Ollama providers.

## Gateway

```go
// OpenAI
gw := ai.New("openai", "sk-...", "", "gpt-4")

// Anthropic
gw := ai.New("anthropic", "sk-...", "", "claude-3-opus")

// Ollama (local)
gw := ai.New("ollama", "", "", "llama3")

// Custom base URL
gw := ai.New("openai", "sk-...", "https://custom.api/v1", "gpt-4")
```

## Chat

```go
resp, err := gw.Chat([]ai.Message{
    {Role: "system", Content: "You are a helpful assistant."},
    {Role: "user", Content: "What is Go?"},
})

answer := resp.Choices[0].Message.Content

// Options
resp, err := gw.Chat(messages,
    ai.WithTemperature(0.7),
    ai.WithMaxTokens(1024),
    ai.WithModel("gpt-4-turbo"),
    ai.WithStream(),
)
```

## Prompt (Convenience)

```go
answer, err := gw.Prompt(
    "You are a helpful assistant.",
    "What is Go?",
)
```

## Response

```go
type ChatResponse struct {
    ID      string
    Model   string
    Choices []struct {
        Message struct {
            Role    string
            Content string
        }
    }
    Usage struct {
        PromptTokens     int
        CompletionTokens int
        TotalTokens      int
    }
}
```

## Implementation

Uses `console.Http()` for requests, with:
- JSON content type
- Bearer token auth
- 60-second timeout
- Automatic base URL resolution per provider
