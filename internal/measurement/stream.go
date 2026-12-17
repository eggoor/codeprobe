package measurement

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/eggoor/codeprobe/internal/inference"
)

// CollectedStream is the result of consuming a provider stream.
type CollectedStream struct {
	Text               string
	InputTokens        int
	OutputTokens       int
	ReasoningTokens    int
	CachedPromptTokens int
	TTFT               time.Duration
	Decode             time.Duration
	InterTokenLatency  []time.Duration
	FinishReason       string
	ServerTimings      *inference.ServerTimings
}

// CollectStream consumes a stream, recording time to first token and
// inter-token latencies. started must be the time immediately before the
// request was sent.
func CollectStream(stream inference.Stream, started time.Time) (CollectedStream, error) {
	if stream == nil {
		return CollectedStream{}, errors.New("stream is nil")
	}
	if started.IsZero() {
		started = time.Now()
	}

	var result CollectedStream
	var firstTokenAt time.Time
	var lastTokenAt time.Time
	var streamErr error

	for {
		event, err := stream.Recv()
		now := time.Now()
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
		if event.Timings != nil {
			result.ServerTimings = event.Timings
		}

		if event.Text != "" {
			if firstTokenAt.IsZero() {
				firstTokenAt = now
				result.TTFT = now.Sub(started)
			} else {
				gap := now.Sub(lastTokenAt)
				if gap > 0 {
					result.InterTokenLatency = append(result.InterTokenLatency, gap)
				}
			}
			lastTokenAt = now
		}

		if event.Done {
			break
		}
	}

	if !firstTokenAt.IsZero() {
		result.Decode = lastTokenAt.Sub(firstTokenAt)
	}
	if err := stream.Close(); err != nil {
		streamErr = errors.Join(streamErr, fmt.Errorf("close stream: %w", err))
	}
	return result, streamErr
}

// NormalizeOutput applies the documented comparison normalization: CRLF and
// CR become LF, and trailing whitespace on the final line and trailing blank
// lines are removed.
func NormalizeOutput(value string) string {
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")
	value = strings.TrimRight(value, " \t\n")
	return value
}
