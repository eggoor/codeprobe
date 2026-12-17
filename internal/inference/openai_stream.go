package inference

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const maxSSELineSize = 1 << 20

type openAIStreamChunk struct {
	Model   string          `json:"model"`
	Error   json.RawMessage `json:"error"`
	Choices []struct {
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage   *openAIUsage    `json:"usage"`
	Timings json.RawMessage `json:"timings"`
}

type openAIStream struct {
	reader *bufio.Reader
	body   io.ReadCloser
	done   bool
	closed bool
}

func (p *OpenAICompatibleProvider) Stream(ctx context.Context, request Request) (Stream, error) {
	if err := ValidateRequest(request); err != nil {
		return nil, err
	}

	payload := openAIChatRequest{
		Model:       request.Model,
		Messages:    make([]openAIMessage, 0, 2),
		MaxTokens:   request.MaxTokens,
		Temperature: request.Temperature,
		TopP:        request.TopP,
		TopK:        request.TopK,
		Seed:        request.Seed,
		Stop:        request.Stop,
		Stream:      true,
	}
	if p.streamUsage {
		payload.StreamOptions = &openAIStreamOptions{IncludeUsage: true}
	}

	if request.System != "" {
		payload.Messages = append(payload.Messages, openAIMessage{
			Role:    "system",
			Content: request.System,
		})
	}
	payload.Messages = append(payload.Messages, openAIMessage{
		Role:    "user",
		Content: request.Prompt,
	})

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode streaming request: %w", err)
	}

	httpRequest, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		p.baseURL+"/chat/completions",
		bytes.NewReader(body),
	)
	if err != nil {
		return nil, fmt.Errorf("create streaming request: %w", err)
	}

	httpRequest.Header.Set("Content-Type", "application/json")
	httpRequest.Header.Set("Accept", "text/event-stream")
	if p.apiKey != "" {
		httpRequest.Header.Set("Authorization", "Bearer "+p.apiKey)
	}

	response, err := p.client.Do(httpRequest)
	if err != nil {
		return nil, fmt.Errorf("send streaming request: %w", wrapTransportError(ctx, err))
	}

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		defer response.Body.Close()
		errorBody, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, httpStatusError(response.StatusCode, string(errorBody))
	}

	return &openAIStream{
		reader: bufio.NewReader(response.Body),
		body:   response.Body,
	}, nil
}

func (s *openAIStream) Recv() (StreamEvent, error) {
	if s.closed {
		return StreamEvent{}, io.ErrClosedPipe
	}
	if s.done {
		return StreamEvent{Done: true}, nil
	}

	var data strings.Builder

	for {
		line, err := s.readLine()
		if line != "" && (err == nil || err == io.EOF) {
			line = strings.TrimSuffix(line, "\n")
			line = strings.TrimSuffix(line, "\r")

			if line == "" {
				if data.Len() > 0 {
					return s.decodeEvent(data.String())
				}
			} else if !strings.HasPrefix(line, ":") && strings.HasPrefix(line, "data:") {
				value := strings.TrimPrefix(line, "data:")
				value = strings.TrimPrefix(value, " ")
				if data.Len() > 0 {
					data.WriteByte('\n')
				}
				data.WriteString(value)
				if data.Len() > maxSSELineSize {
					return StreamEvent{}, fmt.Errorf("SSE event exceeds maximum size")
				}
			}
		}

		if err != nil {
			if err == io.EOF {
				if data.Len() > 0 {
					return s.decodeEvent(data.String())
				}
				return StreamEvent{}, io.ErrUnexpectedEOF
			}
			return StreamEvent{}, err
		}
	}
}

func (s *openAIStream) readLine() (string, error) {
	var line strings.Builder

	for {
		part, err := s.reader.ReadSlice('\n')
		if line.Len()+len(part) > maxSSELineSize {
			return "", fmt.Errorf("SSE line exceeds maximum size")
		}
		line.Write(part)

		if err == bufio.ErrBufferFull {
			continue
		}
		if err != nil {
			return line.String(), err
		}
		return line.String(), nil
	}
}

func (s *openAIStream) decodeEvent(data string) (StreamEvent, error) {
	if data == "[DONE]" {
		s.done = true
		return StreamEvent{Done: true}, nil
	}

	var chunk openAIStreamChunk
	if err := json.Unmarshal([]byte(data), &chunk); err != nil {
		return StreamEvent{}, fmt.Errorf("decode streaming response: %w", err)
	}

	if err := streamPayloadError(chunk.Error); err != nil {
		return StreamEvent{}, err
	}

	event := StreamEvent{}
	if chunk.Usage != nil {
		event.InputTokens = chunk.Usage.PromptTokens
		event.OutputTokens = chunk.Usage.CompletionTokens
		event.ReasoningTokens = chunk.Usage.CompletionTokensDetails.ReasoningTokens
		event.CachedPromptTokens = chunk.Usage.PromptTokensDetails.CachedTokens
	}

	if len(chunk.Choices) > 0 {
		event.Text = chunk.Choices[0].Delta.Content
		event.FinishReason = chunk.Choices[0].FinishReason
	}

	event.Timings = parseServerTimings(chunk.Timings)

	return event, nil
}

// streamPayloadError converts an error object embedded in an SSE data event
// into a Go error. A null or absent error field yields nil.
func streamPayloadError(raw json.RawMessage) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	var message string
	if err := json.Unmarshal(trimmed, &message); err == nil {
		return fmt.Errorf("streaming error: %s", message)
	}
	var object struct {
		Message string `json:"message"`
		Type    string `json:"type"`
		Code    any    `json:"code"`
	}
	if err := json.Unmarshal(trimmed, &object); err == nil {
		if object.Message != "" {
			return fmt.Errorf("streaming error: %s", object.Message)
		}
		if object.Type != "" || object.Code != nil {
			return fmt.Errorf("streaming error: type=%s code=%v", object.Type, object.Code)
		}
	}
	return fmt.Errorf("streaming error: %s", string(trimmed))
}

func (s *openAIStream) Close() error {
	if s.closed {
		return nil
	}
	s.closed = true
	return s.body.Close()
}
