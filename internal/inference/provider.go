package inference

import (
	"context"
	"time"
)

// ModelInfo describes a model exposed by an inference provider.
type ModelInfo struct {
	ID       string
	Name     string
	Provider string
}

// Request contains the input and generation settings.
type Request struct {
	Model       string
	System      string
	Prompt      string
	MaxTokens   int
	Temperature *float64
	TopP        *float64
	TopK        *int
	Seed        *int64
	Stop        []string
}

// ServerTimings are timings measured by the inference server. Nil fields were not reported.
type ServerTimings struct {
	PromptMS    *float64
	PredictedMS *float64
	QueueMS     *float64
}

// Response contains the result of a generation request.
type Response struct {
	Model              string
	Text               string
	InputTokens        int
	OutputTokens       int
	ReasoningTokens    int
	CachedPromptTokens int
	FinishReason       string
	// Duration is client-measured elapsed time for the generation request.
	Duration time.Duration
	// Timings are server-reported timings, when available.
	Timings *ServerTimings
}

// StreamEvent represents one event received during generation.
type StreamEvent struct {
	Text               string
	InputTokens        int
	OutputTokens       int
	ReasoningTokens    int
	CachedPromptTokens int
	FinishReason       string
	Done               bool
	// Timings are server-reported timings, when available.
	Timings *ServerTimings
}

// Stream provides incremental generation events.
type Stream interface {
	Recv() (StreamEvent, error)
	Close() error
}

// Provider defines the common interface for inference backends.
type Provider interface {
	Models(ctx context.Context) ([]ModelInfo, error)
	Generate(ctx context.Context, request Request) (Response, error)
	Stream(ctx context.Context, request Request) (Stream, error)
}
