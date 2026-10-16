package llm

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

// MockClient provides deterministic streaming and completion responses for testing and offline dev.
type MockClient struct {
	mu           sync.Mutex
	customReply  string
	chunkDelay   time.Duration
	forceError   error
	requestCount int
}

// NewMockClient creates a new mock LLM client with sensible default behavior.
func NewMockClient() *MockClient {
	return &MockClient{
		chunkDelay: 10 * time.Millisecond,
	}
}

// WithCustomReply sets a custom response text.
func (m *MockClient) WithCustomReply(reply string) *MockClient {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.customReply = reply
	return m
}

// WithChunkDelay sets the simulated latency per chunk.
func (m *MockClient) WithChunkDelay(d time.Duration) *MockClient {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.chunkDelay = d
	return m
}

// WithForceError sets an error to be returned on the next call.
func (m *MockClient) WithForceError(err error) *MockClient {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.forceError = err
	return m
}

// RequestCount returns the total number of calls received.
func (m *MockClient) RequestCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.requestCount
}

func (m *MockClient) StreamCompletion(ctx context.Context, req CompletionRequest, onDelta func(chunk string) error) (*CompletionResponse, error) {
	m.mu.Lock()
	m.requestCount++
	err := m.forceError
	reply := m.customReply
	delay := m.chunkDelay
	m.mu.Unlock()

	if err != nil {
		return nil, err
	}
	if len(req.Messages) == 0 {
		return nil, ErrEmptyMessages
	}

	if reply == "" {
		reply = "We can work on gradual desensitization and positive reinforcement to help your pet remain calm and confident."
	}

	chunks := strings.Split(reply, " ")
	var fullText strings.Builder
	msgID := fmt.Sprintf("mock_msg_%d", time.Now().UnixNano())

	for i, word := range chunks {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(delay):
		}

		delta := word
		if i < len(chunks)-1 {
			delta += " "
		}

		fullText.WriteString(delta)
		if onDelta != nil {
			if dErr := onDelta(delta); dErr != nil {
				return nil, dErr
			}
		}
	}

	model := req.Model
	if model == "" {
		if req.Tier == Tier2Clinical {
			model = "mock-clinical-tier2"
		} else {
			model = "mock-fast-tier1"
		}
	}

	content := fullText.String()
	return &CompletionResponse{
		MessageID:   msgID,
		Content:     content,
		Model:       model,
		TotalTokens: len(content) / 4,
		StopReason:  "end_turn",
	}, nil
}

func (m *MockClient) GenerateCompletion(ctx context.Context, req CompletionRequest) (*CompletionResponse, error) {
	m.mu.Lock()
	m.requestCount++
	err := m.forceError
	reply := m.customReply
	m.mu.Unlock()

	if err != nil {
		return nil, err
	}
	if len(req.Messages) == 0 {
		return nil, ErrEmptyMessages
	}

	if reply == "" {
		reply = "We can work on gradual desensitization and positive reinforcement to help your pet remain calm and confident."
	}

	model := req.Model
	if model == "" {
		if req.Tier == Tier2Clinical {
			model = "mock-clinical-tier2"
		} else {
			model = "mock-fast-tier1"
		}
	}

	return &CompletionResponse{
		MessageID:   fmt.Sprintf("mock_msg_%d", time.Now().UnixNano()),
		Content:     reply,
		Model:       model,
		TotalTokens: len(reply) / 4,
		StopReason:  "end_turn",
	}, nil
}
