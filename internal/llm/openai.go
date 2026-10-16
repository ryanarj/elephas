package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// OpenAIConfig configures an OpenAI-compatible endpoint.
type OpenAIConfig struct {
	BaseURL       string // e.g. "https://api.openai.com/v1" or Gemini's v1beta/openai
	APIKey        string
	FastModel     string // e.g. "gpt-4o-mini" or "gemini-1.5-flash"
	ClinicalModel string // e.g. "gpt-4o" or "gemini-1.5-pro"
	HTTPClient    *http.Client
}

// OpenAIClient implements Client for OpenAI and OpenAI-compatible gateways.
type OpenAIClient struct {
	baseURL       string
	apiKey        string
	fastModel     string
	clinicalModel string
	httpClient    *http.Client
}

// NewOpenAIClient creates a new OpenAI client.
func NewOpenAIClient(cfg OpenAIConfig) *OpenAIClient {
	baseURL := strings.TrimRight(cfg.BaseURL, "/")
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	fastModel := cfg.FastModel
	if fastModel == "" {
		fastModel = "gpt-4o-mini"
	}
	clinicalModel := cfg.ClinicalModel
	if clinicalModel == "" {
		clinicalModel = "gpt-4o"
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{
			Timeout: 90 * time.Second,
		}
	}

	return &OpenAIClient{
		baseURL:       baseURL,
		apiKey:        cfg.APIKey,
		fastModel:     fastModel,
		clinicalModel: clinicalModel,
		httpClient:    httpClient,
	}
}

type openAIMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openAIChatRequest struct {
	Model       string          `json:"model"`
	Messages    []openAIMessage `json:"messages"`
	Stream      bool            `json:"stream"`
	Temperature *float64        `json:"temperature,omitempty"`
	MaxTokens   int             `json:"max_tokens,omitempty"`
}

type openAIChatResponse struct {
	ID      string `json:"id"`
	Model   string `json:"model"`
	Choices []struct {
		Message struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		TotalTokens int `json:"total_tokens"`
	} `json:"usage"`
}

type openAIStreamChunk struct {
	ID      string `json:"id"`
	Model   string `json:"model"`
	Choices []struct {
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
		FinishReason *string `json:"finish_reason"`
	} `json:"choices"`
}

func (c *OpenAIClient) resolveModel(req CompletionRequest) string {
	if req.Model != "" {
		return req.Model
	}
	if req.Tier == Tier2Clinical {
		return c.clinicalModel
	}
	return c.fastModel
}

func (c *OpenAIClient) StreamCompletion(ctx context.Context, req CompletionRequest, onDelta func(chunk string) error) (*CompletionResponse, error) {
	if len(req.Messages) == 0 {
		return nil, ErrEmptyMessages
	}

	model := c.resolveModel(req)

	openAIMsgs := make([]openAIMessage, len(req.Messages))
	for i, m := range req.Messages {
		openAIMsgs[i] = openAIMessage{
			Role:    string(m.Role),
			Content: m.Content,
		}
	}

	var temp *float64
	if req.Temperature > 0 {
		t := req.Temperature
		temp = &t
	}

	chatReq := openAIChatRequest{
		Model:       model,
		Messages:    openAIMsgs,
		Stream:      true,
		Temperature: temp,
		MaxTokens:   req.MaxTokens,
	}

	reqBody, err := json.Marshal(chatReq)
	if err != nil {
		return nil, fmt.Errorf("failed to encode request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(reqBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create http request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("http request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		errBytes, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("openai api error (status %d): %s", resp.StatusCode, string(errBytes))
	}

	reader := bufio.NewReader(resp.Body)
	var fullText strings.Builder
	messageID := fmt.Sprintf("msg_%d", time.Now().UnixNano())
	stopReason := "end_turn"

	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			if errorsIsEOF(err) {
				break
			}
			return nil, fmt.Errorf("error reading stream: %w", err)
		}

		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, ":") {
			continue // keepalive / ping
		}

		if !strings.HasPrefix(line, "data: ") {
			continue
		}

		payload := strings.TrimPrefix(line, "data: ")
		if payload == "[DONE]" {
			break
		}

		var chunk openAIStreamChunk
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			// Some proxies may emit extra fields; ignore unparseable metadata lines
			continue
		}

		if chunk.ID != "" {
			messageID = chunk.ID
		}
		if chunk.Model != "" {
			model = chunk.Model
		}

		for _, choice := range chunk.Choices {
			if choice.FinishReason != nil && *choice.FinishReason != "" {
				stopReason = *choice.FinishReason
			}
			if choice.Delta.Content != "" {
				fullText.WriteString(choice.Delta.Content)
				if onDelta != nil {
					if dErr := onDelta(choice.Delta.Content); dErr != nil {
						return nil, dErr
					}
				}
			}
		}
	}

	content := fullText.String()
	totalTokens := len(content) / 4

	return &CompletionResponse{
		MessageID:   messageID,
		Content:     content,
		Model:       model,
		TotalTokens: totalTokens,
		StopReason:  stopReason,
	}, nil
}

func (c *OpenAIClient) GenerateCompletion(ctx context.Context, req CompletionRequest) (*CompletionResponse, error) {
	if len(req.Messages) == 0 {
		return nil, ErrEmptyMessages
	}

	model := c.resolveModel(req)

	openAIMsgs := make([]openAIMessage, len(req.Messages))
	for i, m := range req.Messages {
		openAIMsgs[i] = openAIMessage{
			Role:    string(m.Role),
			Content: m.Content,
		}
	}

	var temp *float64
	if req.Temperature > 0 {
		t := req.Temperature
		temp = &t
	}

	chatReq := openAIChatRequest{
		Model:       model,
		Messages:    openAIMsgs,
		Stream:      false,
		Temperature: temp,
		MaxTokens:   req.MaxTokens,
	}

	reqBody, err := json.Marshal(chatReq)
	if err != nil {
		return nil, fmt.Errorf("failed to encode request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(reqBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create http request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("http request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		errBytes, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("openai api error (status %d): %s", resp.StatusCode, string(errBytes))
	}

	var chatResp openAIChatResponse
	if err := json.NewDecoder(resp.Body).Decode(&chatResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	content := ""
	stopReason := "end_turn"
	if len(chatResp.Choices) > 0 {
		content = chatResp.Choices[0].Message.Content
		if chatResp.Choices[0].FinishReason != "" {
			stopReason = chatResp.Choices[0].FinishReason
		}
	}

	totalTokens := chatResp.Usage.TotalTokens
	if totalTokens == 0 {
		totalTokens = len(content) / 4
	}

	return &CompletionResponse{
		MessageID:   chatResp.ID,
		Content:     content,
		Model:       chatResp.Model,
		TotalTokens: totalTokens,
		StopReason:  stopReason,
	}, nil
}

func errorsIsEOF(err error) bool {
	return err == io.EOF
}
