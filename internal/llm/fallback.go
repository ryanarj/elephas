package llm

import (
	"context"
	"fmt"
	"sync/atomic"
)

// FallbackClient provides automated fallback from a primary LLM provider to a secondary provider.
type FallbackClient struct {
	primary  Client
	fallback Client
	onFail   func(err error)
}

// NewFallbackClient wraps a primary client with a fallback client.
func NewFallbackClient(primary Client, fallback Client, onFail func(err error)) *FallbackClient {
	return &FallbackClient{
		primary:  primary,
		fallback: fallback,
		onFail:   onFail,
	}
}

func (c *FallbackClient) StreamCompletion(ctx context.Context, req CompletionRequest, onDelta func(chunk string) error) (*CompletionResponse, error) {
	if c.primary == nil {
		if c.fallback != nil {
			return c.fallback.StreamCompletion(ctx, req, onDelta)
		}
		return nil, ErrProviderUnavailable
	}

	var chunksEmitted int64

	interceptDelta := func(chunk string) error {
		atomic.AddInt64(&chunksEmitted, 1)
		if onDelta != nil {
			return onDelta(chunk)
		}
		return nil
	}

	resp, err := c.primary.StreamCompletion(ctx, req, interceptDelta)
	if err == nil {
		return resp, nil
	}

	// If chunks were already emitted to the client, we cannot cleanly switch providers mid-stream
	if atomic.LoadInt64(&chunksEmitted) > 0 {
		return resp, err
	}

	if c.fallback == nil {
		return nil, err
	}

	if c.onFail != nil {
		c.onFail(err)
	}

	// Fallback to secondary provider
	fallbackResp, fErr := c.fallback.StreamCompletion(ctx, req, onDelta)
	if fErr != nil {
		return nil, fmt.Errorf("primary failed (%v); fallback also failed: %w", err, fErr)
	}
	return fallbackResp, nil
}

func (c *FallbackClient) GenerateCompletion(ctx context.Context, req CompletionRequest) (*CompletionResponse, error) {
	if c.primary == nil {
		if c.fallback != nil {
			return c.fallback.GenerateCompletion(ctx, req)
		}
		return nil, ErrProviderUnavailable
	}

	resp, err := c.primary.GenerateCompletion(ctx, req)
	if err == nil {
		return resp, nil
	}

	if c.fallback == nil {
		return nil, err
	}

	if c.onFail != nil {
		c.onFail(err)
	}

	fallbackResp, fErr := c.fallback.GenerateCompletion(ctx, req)
	if fErr != nil {
		return nil, fmt.Errorf("primary failed (%v); fallback also failed: %w", err, fErr)
	}
	return fallbackResp, nil
}
