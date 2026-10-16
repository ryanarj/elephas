package llm

import (
	"context"
	"errors"
)

// Common error definitions
var (
	ErrEmptyMessages       = errors.New("messages slice cannot be empty")
	ErrProviderUnavailable = errors.New("llm provider is unavailable")
	ErrStreamAborted       = errors.New("streaming aborted by client")
)

// Role represents the conversational actor in an LLM dialog.
type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// Message encapsulates a single turn in a conversation.
type Message struct {
	Role    Role   `json:"role"`
	Content string `json:"content"`
}

// ModelTier determines routing between cost-efficient fast models and deep clinical reasoning models.
type ModelTier string

const (
	Tier1Fast     ModelTier = "tier1_fast"     // e.g. gemini-1.5-flash / gpt-4o-mini
	Tier2Clinical ModelTier = "tier2_clinical" // e.g. gpt-4o / gemini-1.5-pro
)

// CompletionRequest contains parameters passed to an LLM provider.
type CompletionRequest struct {
	Messages    []Message `json:"messages"`
	Model       string    `json:"model,omitempty"`
	Tier        ModelTier `json:"tier,omitempty"`
	Temperature float64   `json:"temperature,omitempty"`
	MaxTokens   int       `json:"max_tokens,omitempty"`
}

// CompletionResponse encapsulates the aggregated output of an inference call.
type CompletionResponse struct {
	MessageID   string `json:"message_id"`
	Content     string `json:"content"`
	Model       string `json:"model"`
	TotalTokens int    `json:"total_tokens"`
	StopReason  string `json:"stop_reason"`
}

// Client defines the contract for streaming and non-streaming LLM inference.
type Client interface {
	StreamCompletion(ctx context.Context, req CompletionRequest, onDelta func(chunk string) error) (*CompletionResponse, error)
	GenerateCompletion(ctx context.Context, req CompletionRequest) (*CompletionResponse, error)
}
