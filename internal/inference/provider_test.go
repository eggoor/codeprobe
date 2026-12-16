package inference

import (
	"context"
	"testing"
	"time"
)

type testProvider struct{}

func (testProvider) Models(context.Context) ([]ModelInfo, error) {
	return []ModelInfo{{ID: "test-id", Name: "test-model", Provider: "test"}}, nil
}

func (testProvider) Generate(_ context.Context, request Request) (Response, error) {
	return Response{
		Model:        request.Model,
		Text:         "generated output",
		InputTokens:  10,
		OutputTokens: 5,
		Duration:     time.Millisecond,
	}, nil
}

func (testProvider) Stream(context.Context, Request) (Stream, error) {
	return &testStream{}, nil
}

type testStream struct {
	events []StreamEvent
	index  int
	closed bool
}

func (s *testStream) Recv() (StreamEvent, error) {
	if s.index >= len(s.events) {
		return StreamEvent{Done: true}, nil
	}

	event := s.events[s.index]
	s.index++
	return event, nil
}

func (s *testStream) Close() error {
	s.closed = true
	return nil
}

func TestProviderContract(t *testing.T) {
	var provider Provider = testProvider{}
	ctx := context.Background()

	models, err := provider.Models(ctx)
	if err != nil {
		t.Fatalf("Models() error = %v", err)
	}
	if len(models) != 1 || models[0].ID != "test-id" {
		t.Fatalf("Models() = %#v, want one test model", models)
	}

	response, err := provider.Generate(ctx, Request{Model: "test-model", Prompt: "hello"})
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if response.Text != "generated output" || response.OutputTokens != 5 {
		t.Errorf("Generate() = %#v, unexpected response", response)
	}

	stream, err := provider.Stream(ctx, Request{Model: "test-model", Prompt: "hello"})
	if err != nil {
		t.Fatalf("Stream() error = %v", err)
	}
	if err := stream.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
}

func TestStreamEvents(t *testing.T) {
	stream := &testStream{
		events: []StreamEvent{
			{Text: "hello "},
			{Text: "world", OutputTokens: 2},
			{Done: true},
		},
	}

	first, err := stream.Recv()
	if err != nil || first.Text != "hello " {
		t.Fatalf("first Recv() = %#v, %v", first, err)
	}

	second, err := stream.Recv()
	if err != nil || second.Text != "world" || second.OutputTokens != 2 {
		t.Fatalf("second Recv() = %#v, %v", second, err)
	}

	third, err := stream.Recv()
	if err != nil || !third.Done {
		t.Fatalf("third Recv() = %#v, %v", third, err)
	}

	if err := stream.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if !stream.closed {
		t.Error("expected stream to be closed")
	}
}
