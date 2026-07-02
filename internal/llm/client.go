package llm

import "context"

// Message represents a single chat message.
type Message struct {
	Role    string `json:"role"` // "system" | "user" | "assistant"
	Content string `json:"content"`
}

// ChatRequest is the request body for a chat completion API call.
type ChatRequest struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
}

// ChatChoice represents one choice in a chat completion response.
type ChatChoice struct {
	Message Message `json:"message"`
}

// ChatResponse is the response body from a chat completion API call.
type ChatResponse struct {
	Choices []ChatChoice `json:"choices"`
}

// LLMClient is the abstract interface for LLM calls.
type LLMClient interface {
	Chat(ctx context.Context, messages []Message) (string, error)
}
