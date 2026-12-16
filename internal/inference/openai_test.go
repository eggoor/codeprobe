package inference

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestOpenAIProviderModels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Errorf("path = %q, want /v1/models", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Error("missing or incorrect authorization header")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"model-a"},{"id":"model-b"}]}`))
	}))
	defer server.Close()

	provider, err := NewOpenAICompatibleProvider(OpenAIConfig{
		BaseURL: server.URL + "/v1/",
		APIKey:  "test-key",
	})
	if err != nil {
		t.Fatal(err)
	}

	models, err := provider.Models(context.Background())
	if err != nil {
		t.Fatalf("Models() error = %v", err)
	}
	if len(models) != 2 {
		t.Fatalf("Models() returned %d models, want 2", len(models))
	}
	if models[0].ID != "model-a" || models[0].Provider != "openai-compatible" {
		t.Errorf("unexpected first model: %#v", models[0])
	}
}

func TestOpenAIProviderGenerate(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}

		var request openAIChatRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode request: %v", err)
		}
		if request.Model != "model-a" || len(request.Messages) != 2 {
			t.Errorf("unexpected request payload: %#v", request)
		}
		if request.Messages[0].Role != "system" || request.Messages[1].Role != "user" {
			t.Errorf("unexpected message roles: %#v", request.Messages)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"model":"model-a",
			"choices":[{"message":{"content":"generated result"}}],
			"usage":{"prompt_tokens":12,"completion_tokens":7}
		}`))
	}))
	defer server.Close()

	provider, err := NewOpenAICompatibleProvider(OpenAIConfig{BaseURL: server.URL + "/v1"})
	if err != nil {
		t.Fatal(err)
	}

	response, err := provider.Generate(context.Background(), Request{
		Model:  "model-a",
		System: "You are a coding assistant.",
		Prompt: "Write a function.",
	})
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if response.Text != "generated result" {
		t.Errorf("Text = %q", response.Text)
	}
	if response.InputTokens != 12 || response.OutputTokens != 7 {
		t.Errorf("unexpected token usage: %#v", response)
	}
	if response.Model != "model-a" || response.Duration <= 0 {
		t.Errorf("unexpected response metadata: %#v", response)
	}
}

func TestOpenAIProviderHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "model unavailable", http.StatusNotFound)
	}))
	defer server.Close()

	provider, err := NewOpenAICompatibleProvider(OpenAIConfig{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}

	_, err = provider.Generate(context.Background(), Request{
		Model:  "missing",
		Prompt: "hello",
	})
	if err == nil {
		t.Fatal("expected HTTP error")
	}
	if !errors.Is(err, ErrModelNotFound) {
		t.Fatalf("Generate() error = %v, want ErrModelNotFound", err)
	}
}

func TestOpenAIProviderInvalidConfiguration(t *testing.T) {
	_, err := NewOpenAICompatibleProvider(OpenAIConfig{})
	if err == nil {
		t.Fatal("expected error for missing base URL")
	}
}

func TestOpenAIProviderInvalidRequest(t *testing.T) {
	provider, err := NewOpenAICompatibleProvider(OpenAIConfig{BaseURL: "http://localhost"})
	if err != nil {
		t.Fatal(err)
	}

	_, err = provider.Generate(context.Background(), Request{})
	if err == nil {
		t.Fatal("expected request validation error")
	}
}

func TestOpenAIProviderGenerateContextErrors(t *testing.T) {
	t.Run("deadline", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(200 * time.Millisecond)
		}))
		defer server.Close()

		provider, err := NewOpenAICompatibleProvider(OpenAIConfig{
			BaseURL: server.URL,
			Client:  &http.Client{Timeout: 50 * time.Millisecond},
		})
		if err != nil {
			t.Fatal(err)
		}

		_, err = provider.Generate(context.Background(), Request{Model: "m", Prompt: "hi"})
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("error = %v, want context.DeadlineExceeded", err)
		}
		if errors.Is(err, ErrUnavailable) {
			t.Fatalf("error = %v, must not be classified as ErrUnavailable", err)
		}
	})

	t.Run("canceled", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		defer server.Close()

		provider, err := NewOpenAICompatibleProvider(OpenAIConfig{BaseURL: server.URL})
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		_, err = provider.Generate(ctx, Request{Model: "m", Prompt: "hi"})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want context.Canceled", err)
		}
		if errors.Is(err, ErrUnavailable) {
			t.Fatalf("error = %v, must not be classified as ErrUnavailable", err)
		}
	})
}

func TestOpenAIProviderGenerateUnavailable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	baseURL := server.URL
	server.Close()

	provider, err := NewOpenAICompatibleProvider(OpenAIConfig{BaseURL: baseURL})
	if err != nil {
		t.Fatal(err)
	}
	_, err = provider.Generate(context.Background(), Request{Model: "m", Prompt: "hi"})
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("error = %v, want ErrUnavailable", err)
	}
}

func TestOpenAIProviderRejectsInvalidBaseURLs(t *testing.T) {
	tests := []struct {
		name    string
		baseURL string
	}{
		{"malformed URL", "http://[::1"},
		{"unsupported scheme", "ftp://localhost"},
		{"missing host", "http:///v1"},
		{"embedded credentials", "https://user:pass@example.com/v1"},
		{"relative URL", "/v1"},
		{"query string", "https://example.com/v1?api=1"},
		{"fragment", "https://example.com/v1#fragment"},
		{"empty query marker", "https://example.com/v1?"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := NewOpenAICompatibleProvider(OpenAIConfig{
				BaseURL: test.baseURL,
			})
			if err == nil {
				t.Fatalf("expected invalid base URL error for %q", test.baseURL)
			}
		})
	}
}
