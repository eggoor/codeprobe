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
	Model   string `json:"model"`
	Choices []struct {
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *openAIUsage `json:"usage"`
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
		return nil, fmt.Errorf("send streaming request: %w: %w", ErrUnavailable, err)
	}

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		defer response.Body.Close()
		errorBody, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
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
		if err != nil {
			if err == io.EOF && data.Len() > 0 {
				return s.decodeEvent(data.String())
			}
			if err == io.EOF {
				return StreamEvent{}, io.ErrUnexpectedEOF
			}
			return StreamEvent{}, err
		}

		line = strings.TrimSuffix(line, "\n")
		line = strings.TrimSuffix(line, "\r")

		if line == "" {
			if data.Len() == 0 {
				continue
			}
			return s.decodeEvent(data.String())
		}

		if strings.HasPrefix(line, ":") {
			continue
		}

		if strings.HasPrefix(line, "data:") {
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

	return event, nil
}

func (s *openAIStream) Close() error {
	if s.closed {
		return nil
	}
	s.closed = true
	return s.body.Close()
}
