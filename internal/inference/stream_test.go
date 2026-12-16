package inference

import (
	"errors"
	"testing"
)

type collectingTestStream struct {
	events   []StreamEvent
	index    int
	recvErr  error
	closeErr error
	closed   bool
}

func (s *collectingTestStream) Recv() (StreamEvent, error) {
	if s.recvErr != nil {
		return StreamEvent{}, s.recvErr
	}
	if s.index >= len(s.events) {
		return StreamEvent{}, errors.New("unexpected end of test stream")
	}
	event := s.events[s.index]
	s.index++
	return event, nil
}

func (s *collectingTestStream) Close() error {
	s.closed = true
	return s.closeErr
}

func TestCollectStream(t *testing.T) {
	stream := &collectingTestStream{
		events: []StreamEvent{
			{Text: "Hello ", InputTokens: 3, ReasoningTokens: 1, CachedPromptTokens: 2},
			{Text: "world", OutputTokens: 2, ReasoningTokens: 2, CachedPromptTokens: 1},
			{Text: "!", OutputTokens: 1, FinishReason: "stop", Done: true},
		},
	}

	result, err := CollectStream(stream)
	if err != nil {
		t.Fatalf("CollectStream() error = %v", err)
	}
	if result.Text != "Hello world!" {
		t.Errorf("Text = %q, want %q", result.Text, "Hello world!")
	}
	if result.InputTokens != 3 {
		t.Errorf("InputTokens = %d, want 3", result.InputTokens)
	}
	if result.OutputTokens != 3 {
		t.Errorf("OutputTokens = %d, want 3", result.OutputTokens)
	}
	if result.ReasoningTokens != 3 {
		t.Errorf("ReasoningTokens = %d, want 3", result.ReasoningTokens)
	}
	if result.CachedPromptTokens != 3 {
		t.Errorf("CachedPromptTokens = %d, want 3", result.CachedPromptTokens)
	}
	if result.FinishReason != "stop" {
		t.Errorf("FinishReason = %q, want stop", result.FinishReason)
	}
	if !stream.closed {
		t.Error("expected stream to be closed")
	}
}

func TestCollectStreamReceiveError(t *testing.T) {
	receiveErr := errors.New("connection lost")
	stream := &collectingTestStream{
		events: []StreamEvent{
			{Text: "partial output", OutputTokens: 2},
		},
		recvErr: receiveErr,
	}

	result, err := CollectStream(stream)
	if !errors.Is(err, receiveErr) {
		t.Errorf("error = %v, want wrapped receive error", err)
	}
	if result.Text != "" {
		t.Errorf("Text = %q, want empty result after immediate receive error", result.Text)
	}
	if !stream.closed {
		t.Error("expected stream to be closed after receive error")
	}
}

func TestCollectStreamCloseError(t *testing.T) {
	closeErr := errors.New("close failed")
	stream := &collectingTestStream{
		events: []StreamEvent{
			{Text: "complete", Done: true},
		},
		closeErr: closeErr,
	}

	result, err := CollectStream(stream)
	if !errors.Is(err, closeErr) {
		t.Errorf("error = %v, want wrapped close error", err)
	}
	if result.Text != "complete" {
		t.Errorf("Text = %q, want complete output", result.Text)
	}
	if !stream.closed {
		t.Error("expected stream to be closed")
	}
}

func TestCollectStreamNil(t *testing.T) {
	_, err := CollectStream(nil)
	if err == nil {
		t.Fatal("expected error for nil stream")
	}
}

func TestCollectStreamCombinedErrors(t *testing.T) {
	receiveErr := errors.New("receive failed")
	closeErr := errors.New("close failed")
	stream := &collectingTestStream{
		recvErr:  receiveErr,
		closeErr: closeErr,
	}

	_, err := CollectStream(stream)
	if !errors.Is(err, receiveErr) {
		t.Errorf("error = %v, want receive error", err)
	}
	if !errors.Is(err, closeErr) {
		t.Errorf("error = %v, want close error", err)
	}
}
