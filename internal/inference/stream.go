package inference

import (
	"errors"
	"fmt"
)

// StreamResult contains the accumulated output and token usage from a stream.
type StreamResult struct {
	Text               string
	InputTokens        int
	OutputTokens       int
	ReasoningTokens    int
	CachedPromptTokens int
	FinishReason       string
}

// CollectStream consumes a stream until its terminal event and closes it.
func CollectStream(stream Stream) (StreamResult, error) {
	if stream == nil {
		return StreamResult{}, errors.New("stream is nil")
	}

	var result StreamResult
	var streamErr error

	for {
		event, err := stream.Recv()
		if err != nil {
			streamErr = fmt.Errorf("receive stream event: %w", err)
			break
		}

		result.Text += event.Text
		result.InputTokens += event.InputTokens
		result.OutputTokens += event.OutputTokens
		result.ReasoningTokens += event.ReasoningTokens
		result.CachedPromptTokens += event.CachedPromptTokens
		if event.FinishReason != "" {
			result.FinishReason = event.FinishReason
		}

		if event.Done {
			break
		}
	}

	if err := stream.Close(); err != nil {
		streamErr = errors.Join(streamErr, fmt.Errorf("close stream: %w", err))
	}

	if streamErr != nil {
		return result, streamErr
	}

	return result, nil
}
