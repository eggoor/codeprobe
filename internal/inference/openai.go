package inference

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"
)

// OpenAIConfig configures an OpenAI-compatible inference endpoint.
type OpenAIConfig struct {
	BaseURL string
	APIKey  string
	Client  *http.Client
	// StreamUsage requests the final usage chunk from streaming responses.
	// It defaults to true. Disable it for servers that reject stream_options.
	StreamUsage *bool
}

// OpenAICompatibleProvider communicates with OpenAI-compatible APIs.
type OpenAICompatibleProvider struct {
	baseURL     string
	apiKey      string
	client      *http.Client
	streamUsage bool
}

// NewOpenAICompatibleProvider creates a provider for an OpenAI-compatible API.
func NewOpenAICompatibleProvider(config OpenAIConfig) (*OpenAICompatibleProvider, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(config.BaseURL), "/")
	if err := ValidateBaseURL(baseURL); err != nil {
		return nil, err
	}

	client := config.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Minute}
	}

	streamUsage := true
	if config.StreamUsage != nil {
		streamUsage = *config.StreamUsage
	}

	return &OpenAICompatibleProvider{
		baseURL:     baseURL,
		apiKey:      config.APIKey,
		client:      client,
		streamUsage: streamUsage,
	}, nil
}

type openAIModelList struct {
	Data []struct {
		ID string `json:"id"`
	} `json:"data"`
}

type openAIChatRequest struct {
	Model         string               `json:"model"`
	Messages      []openAIMessage      `json:"messages"`
	MaxTokens     int                  `json:"max_tokens,omitempty"`
	Temperature   *float64             `json:"temperature,omitempty"`
	TopP          *float64             `json:"top_p,omitempty"`
	TopK          *int                 `json:"top_k,omitempty"`
	Seed          *int64               `json:"seed,omitempty"`
	Stop          []string             `json:"stop,omitempty"`
	Stream        bool                 `json:"stream"`
	StreamOptions *openAIStreamOptions `json:"stream_options,omitempty"`
}

type openAIStreamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

type openAIMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openAIChatResponse struct {
	Model   string `json:"model"`
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage   openAIUsage     `json:"usage"`
	Timings json.RawMessage `json:"timings"`
}

// parseServerTimings decodes an optional server timings object. Invalid,
// missing, or negative values are left unknown; an unexpected JSON shape
// yields nil instead of an error.
func parseServerTimings(raw json.RawMessage) *ServerTimings {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}

	var payload struct {
		PromptMS    json.RawMessage `json:"prompt_ms"`
		PredictedMS json.RawMessage `json:"predicted_ms"`
		QueueMS     json.RawMessage `json:"queue_ms"`
	}
	if err := json.Unmarshal(trimmed, &payload); err != nil {
		return nil
	}

	timings := &ServerTimings{
		PromptMS:    parseTimingValue(payload.PromptMS),
		PredictedMS: parseTimingValue(payload.PredictedMS),
		QueueMS:     parseTimingValue(payload.QueueMS),
	}
	if timings.PromptMS == nil && timings.PredictedMS == nil && timings.QueueMS == nil {
		return nil
	}
	return timings
}

func parseTimingValue(raw json.RawMessage) *float64 {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	var value float64
	if err := json.Unmarshal(trimmed, &value); err != nil {
		return nil
	}
	if value < 0 || math.IsNaN(value) || math.IsInf(value, 0) {
		return nil
	}
	return &value
}

type openAIUsage struct {
	PromptTokens        int `json:"prompt_tokens"`
	CompletionTokens    int `json:"completion_tokens"`
	PromptTokensDetails struct {
		CachedTokens int `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
	CompletionTokensDetails struct {
		ReasoningTokens int `json:"reasoning_tokens"`
	} `json:"completion_tokens_details"`
}

// Models lists models exposed by the endpoint.
func (p *OpenAICompatibleProvider) Models(ctx context.Context) ([]ModelInfo, error) {
	var response openAIModelList
	if err := p.requestJSON(ctx, http.MethodGet, "/models", nil, &response); err != nil {
		return nil, fmt.Errorf("list models: %w", err)
	}

	models := make([]ModelInfo, 0, len(response.Data))
	for _, item := range response.Data {
		models = append(models, ModelInfo{
			ID:       item.ID,
			Name:     item.ID,
			Provider: "openai-compatible",
		})
	}
	return models, nil
}

// Generate performs a non-streaming chat completion.
func (p *OpenAICompatibleProvider) Generate(ctx context.Context, request Request) (Response, error) {
	if err := ValidateRequest(request); err != nil {
		return Response{}, err
	}

	messages := make([]openAIMessage, 0, 2)
	if request.System != "" {
		messages = append(messages, openAIMessage{Role: "system", Content: request.System})
	}
	messages = append(messages, openAIMessage{Role: "user", Content: request.Prompt})

	payload := openAIChatRequest{
		Model:       request.Model,
		Messages:    messages,
		MaxTokens:   request.MaxTokens,
		Temperature: request.Temperature,
		TopP:        request.TopP,
		TopK:        request.TopK,
		Seed:        request.Seed,
		Stop:        request.Stop,
	}

	start := time.Now()
	var result openAIChatResponse
	if err := p.requestJSON(ctx, http.MethodPost, "/chat/completions", payload, &result); err != nil {
		return Response{}, fmt.Errorf("generate completion: %w", err)
	}

	if len(result.Choices) == 0 {
		return Response{}, fmt.Errorf("generate completion: response contains no choices")
	}

	model := result.Model
	if model == "" {
		model = request.Model
	}

	return Response{
		Model:              model,
		Text:               result.Choices[0].Message.Content,
		InputTokens:        result.Usage.PromptTokens,
		OutputTokens:       result.Usage.CompletionTokens,
		ReasoningTokens:    result.Usage.CompletionTokensDetails.ReasoningTokens,
		CachedPromptTokens: result.Usage.PromptTokensDetails.CachedTokens,
		FinishReason:       result.Choices[0].FinishReason,
		Duration:           time.Since(start),
		Timings:            parseServerTimings(result.Timings),
	}, nil
}

func (p *OpenAICompatibleProvider) requestJSON(
	ctx context.Context,
	method string,
	path string,
	body any,
	result any,
) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode request: %w", err)
		}
		reader = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, p.baseURL+path, reader)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if p.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.apiKey)
	}

	resp, err := p.client.Do(req)
	if err != nil {
		return wrapTransportError(ctx, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		return httpStatusError(resp.StatusCode, string(detail))
	}

	if err := json.NewDecoder(resp.Body).Decode(result); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}
