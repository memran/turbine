package ai

import (
	"fmt"
	"time"

	"github.com/memran/go-consolekit/console"
)

type Gateway struct {
	provider string
	apiKey   string
	baseURL  string
	model    string
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ChatRequest struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	Temperature float64   `json:"temperature,omitempty"`
	MaxTokens   int       `json:"max_tokens,omitempty"`
	Stream      bool      `json:"stream,omitempty"`
}

type ChatResponse struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	Model   string `json:"model"`
	Choices []struct {
		Index   int `json:"index"`
		Message struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
}

func New(provider, apiKey, baseURL, model string) *Gateway {
	if baseURL == "" {
		switch provider {
		case "openai":
			baseURL = "https://api.openai.com/v1"
		case "anthropic":
			baseURL = "https://api.anthropic.com/v1"
		case "ollama":
			baseURL = "http://localhost:11434/v1"
		default:
			baseURL = "https://api.openai.com/v1"
		}
	}
	if model == "" {
		model = "gpt-4"
	}

	return &Gateway{
		provider: provider,
		apiKey:   apiKey,
		baseURL:  baseURL,
		model:    model,
	}
}

func (g *Gateway) Chat(messages []Message, opts ...ChatOption) (*ChatResponse, error) {
	req := ChatRequest{
		Model:    g.model,
		Messages: messages,
	}

	for _, opt := range opts {
		opt(&req)
	}

	resp, err := console.Http().
		BaseURL(g.baseURL).
		AsJSON().
		WithToken(g.apiKey).
		Timeout(60*time.Second).
		Post("/chat/completions", req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}

	if resp.IsFailed() {
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode(), resp.Body())
	}

	var result ChatResponse
	if err := resp.JSON(&result); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	return &result, nil
}

func (g *Gateway) Prompt(systemPrompt, userPrompt string) (string, error) {
	messages := []Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userPrompt},
	}

	resp, err := g.Chat(messages)
	if err != nil {
		return "", err
	}

	if len(resp.Choices) == 0 {
		return "", fmt.Errorf("no response choices returned")
	}

	return resp.Choices[0].Message.Content, nil
}

type ChatOption func(*ChatRequest)

func WithTemperature(temp float64) ChatOption {
	return func(r *ChatRequest) {
		r.Temperature = temp
	}
}

func WithMaxTokens(tokens int) ChatOption {
	return func(r *ChatRequest) {
		r.MaxTokens = tokens
	}
}

func WithModel(model string) ChatOption {
	return func(r *ChatRequest) {
		r.Model = model
	}
}

func WithStream() ChatOption {
	return func(r *ChatRequest) {
		r.Stream = true
	}
}
