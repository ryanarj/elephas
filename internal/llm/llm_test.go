package llm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMockClient_StreamCompletion(t *testing.T) {
	client := NewMockClient().
		WithCustomReply("Hello world from TheraPet").
		WithChunkDelay(1 * time.Millisecond)

	var chunks []string
	resp, err := client.StreamCompletion(context.Background(), CompletionRequest{
		Messages: []Message{
			{Role: RoleUser, Content: "Help my dog with barking"},
		},
		Tier: Tier1Fast,
	}, func(chunk string) error {
		chunks = append(chunks, chunk)
		return nil
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if resp.Content != "Hello world from TheraPet" {
		t.Errorf("expected content 'Hello world from TheraPet', got '%s'", resp.Content)
	}

	if len(chunks) == 0 {
		t.Errorf("expected chunks, got none")
	}

	if client.RequestCount() != 1 {
		t.Errorf("expected request count 1, got %d", client.RequestCount())
	}
}

func TestMockClient_EmptyMessages(t *testing.T) {
	client := NewMockClient()
	_, err := client.StreamCompletion(context.Background(), CompletionRequest{}, nil)
	if !errors.Is(err, ErrEmptyMessages) {
		t.Errorf("expected ErrEmptyMessages, got %v", err)
	}
}

func TestFallbackClient_SuccessPrimary(t *testing.T) {
	primary := NewMockClient().WithCustomReply("Primary answer").WithChunkDelay(1 * time.Millisecond)
	fallback := NewMockClient().WithCustomReply("Fallback answer").WithChunkDelay(1 * time.Millisecond)

	var failErr error
	client := NewFallbackClient(primary, fallback, func(err error) {
		failErr = err
	})

	resp, err := client.GenerateCompletion(context.Background(), CompletionRequest{
		Messages: []Message{{Role: RoleUser, Content: "Hello"}},
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "Primary answer" {
		t.Errorf("expected 'Primary answer', got '%s'", resp.Content)
	}
	if failErr != nil {
		t.Errorf("expected no failure callback, got %v", failErr)
	}
}

func TestFallbackClient_Failover(t *testing.T) {
	expectedErr := errors.New("rate limited")
	primary := NewMockClient().WithForceError(expectedErr)
	fallback := NewMockClient().WithCustomReply("Fallback answer").WithChunkDelay(1 * time.Millisecond)

	var failCalled bool
	client := NewFallbackClient(primary, fallback, func(err error) {
		failCalled = true
	})

	resp, err := client.StreamCompletion(context.Background(), CompletionRequest{
		Messages: []Message{{Role: RoleUser, Content: "Hello"}},
	}, nil)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "Fallback answer" {
		t.Errorf("expected 'Fallback answer', got '%s'", resp.Content)
	}
	if !failCalled {
		t.Errorf("expected fail callback to be invoked")
	}
}

func TestOpenAIClient_StreamCompletion(t *testing.T) {
	// Mock OpenAI SSE server
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer test-api-key" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)

		fmt.Fprintf(w, "data: {\"id\":\"cmpl_1\",\"choices\":[{\"delta\":{\"content\":\"Hello \"}}]}\n\n")
		flusher.Flush()
		fmt.Fprintf(w, "data: {\"id\":\"cmpl_1\",\"choices\":[{\"delta\":{\"content\":\"pet!\"}}]}\n\n")
		flusher.Flush()
		fmt.Fprintf(w, "data: [DONE]\n\n")
		flusher.Flush()
	}))
	defer ts.Close()

	client := NewOpenAIClient(OpenAIConfig{
		BaseURL:       ts.URL,
		APIKey:        "test-api-key",
		FastModel:     "gpt-4o-mini",
		ClinicalModel: "gpt-4o",
	})

	var deltas []string
	resp, err := client.StreamCompletion(context.Background(), CompletionRequest{
		Messages: []Message{{Role: RoleUser, Content: "Barking dog"}},
		Tier:     Tier1Fast,
	}, func(chunk string) error {
		deltas = append(deltas, chunk)
		return nil
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if resp.Content != "Hello pet!" {
		t.Errorf("expected 'Hello pet!', got '%s'", resp.Content)
	}
	if len(deltas) != 2 {
		t.Errorf("expected 2 deltas, got %d", len(deltas))
	}
}

func TestRouter_DetermineTier(t *testing.T) {
	// Routine inquiry -> Tier 1
	if tier := DetermineTier(0, 1, "How to teach sit?"); tier != Tier1Fast {
		t.Errorf("expected Tier1Fast, got %s", tier)
	}

	// Dunbar level 3 -> Tier 2
	if tier := DetermineTier(3, 2, "My dog growled"); tier != Tier2Clinical {
		t.Errorf("expected Tier2Clinical, got %s", tier)
	}

	// High FAS score -> Tier 2
	if tier := DetermineTier(0, 5, "Dog is pacing"); tier != Tier2Clinical {
		t.Errorf("expected Tier2Clinical, got %s", tier)
	}

	// High severity phrase -> Tier 2
	if tier := DetermineTier(0, 1, "Dog broke skin during play"); tier != Tier2Clinical {
		t.Errorf("expected Tier2Clinical, got %s", tier)
	}
}

func TestRouter_CheckSafetyRisk(t *testing.T) {
	urgent, msg := CheckSafetyRisk(3, "normal play")
	if !urgent || !strings.Contains(msg, "Dunbar Bite Level 3") {
		t.Errorf("expected Dunbar alert, got %v: %s", urgent, msg)
	}

	urgent, msg = CheckSafetyRisk(0, "dog bit child yesterday")
	if !urgent || !strings.Contains(msg, "child involvement") {
		t.Errorf("expected child alert, got %v: %s", urgent, msg)
	}

	urgent, _ = CheckSafetyRisk(0, "normal barking")
	if urgent {
		t.Errorf("expected no urgent risk for routine barking")
	}
}

func TestRouter_BuildSystemPrompt(t *testing.T) {
	prompt := BuildSystemPrompt("Golden Retriever, 2 yrs", []string{"Reactive to vacuum"})
	if !strings.Contains(prompt, "Fear Free®") {
		t.Errorf("expected Fear Free in prompt")
	}
	if !strings.Contains(prompt, "Golden Retriever") {
		t.Errorf("expected signalment in prompt")
	}
	if !strings.Contains(prompt, "Reactive to vacuum") {
		t.Errorf("expected memory in prompt")
	}
}
