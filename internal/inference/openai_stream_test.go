package inference

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOpenAIProviderStream(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}

		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(
			"data: {\"choices\":[{\"delta\":{\"content\":\"Hello \"}}]}\n\n" +
				"data: {\"choices\":[{\"delta\":{\"content\":\"world\"}}]}\n\n" +
				"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":5,\"completion_tokens\":2}}\n\n" +
				"data: [DONE]\n\n",
		))
	}))
	defer server.Close()

	provider, err := NewOpenAICompatibleProvider(OpenAIConfig{
		BaseURL: server.URL + "/v1",
	})
	if err != nil {
		t.Fatal(err)
	}

	stream, err := provider.Stream(context.Background(), Request{
		Model:  "test-model",
		Prompt: "Say hello",
	})
	if err != nil {
		t.Fatalf("Stream() error = %v", err)
	}

	result, err := CollectStream(stream)
	if err != nil {
		t.Fatalf("CollectStream() error = %v", err)
	}

	if result.Text != "Hello world" {
		t.Errorf("Text = %q, want %q", result.Text, "Hello world")
	}
	if result.InputTokens != 5 || result.OutputTokens != 2 {
		t.Errorf("unexpected token usage: %#v", result)
	}
}

func TestOpenAIProviderStreamHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "service unavailable", http.StatusTooManyRequests)
	}))
	defer server.Close()

	provider, err := NewOpenAICompatibleProvider(OpenAIConfig{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}

	_, err = provider.Stream(context.Background(), Request{
		Model:  "test-model",
		Prompt: "hello",
	})
	if err == nil {
		t.Fatal("expected HTTP error")
	}
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("Stream() error = %v, want ErrRateLimited", err)
	}
}

func TestOpenAIStreamMalformedEvent(t *testing.T) {
	stream := &openAIStream{
		reader: bufio.NewReader(strings.NewReader("data: not-json\n\n")),
		body:   http.NoBody,
	}

	_, err := stream.Recv()
	if err == nil {
		t.Fatal("expected malformed event error")
	}
	_ = stream.Close()
}

func TestOpenAIStreamDone(t *testing.T) {
	stream := &openAIStream{
		reader: bufio.NewReader(strings.NewReader("data: [DONE]\n\n")),
		body:   http.NoBody,
	}

	event, err := stream.Recv()
	if err != nil {
		t.Fatalf("Recv() error = %v", err)
	}
	if !event.Done {
		t.Error("expected terminal event")
	}

	event, err = stream.Recv()
	if err != nil || !event.Done {
		t.Errorf("subsequent Recv() = %#v, %v; want terminal event", event, err)
	}
	_ = stream.Close()
}

func TestOpenAIStreamUnexpectedEOF(t *testing.T) {
	stream := &openAIStream{
		reader: bufio.NewReader(strings.NewReader(
			"data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n",
		)),
		body: http.NoBody,
	}

	result, err := CollectStream(stream)
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("CollectStream() error = %v, want io.ErrUnexpectedEOF", err)
	}
	if result.Text != "partial" {
		t.Errorf("Text = %q, want %q", result.Text, "partial")
	}
}

func TestOpenAIStreamRejectsOversizedLine(t *testing.T) {
	stream := &openAIStream{
		reader: bufio.NewReader(strings.NewReader(
			"data: " + strings.Repeat("x", maxSSELineSize) + "\n",
		)),
		body: http.NoBody,
	}

	_, err := stream.Recv()
	if err == nil || !strings.Contains(err.Error(), "SSE line exceeds maximum size") {
		t.Fatalf("Recv() error = %v, want oversized-line error", err)
	}
	_ = stream.Close()
}

func TestOpenAIProviderStreamUnavailable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	baseURL := server.URL
	server.Close()

	provider, err := NewOpenAICompatibleProvider(OpenAIConfig{BaseURL: baseURL})
	if err != nil {
		t.Fatal(err)
	}

	_, err = provider.Stream(context.Background(), Request{
		Model:  "test-model",
		Prompt: "hello",
	})
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Stream() error = %v, want ErrUnavailable", err)
	}
}
