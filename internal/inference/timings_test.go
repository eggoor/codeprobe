package inference

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func timingValue(value *float64) string {
	if value == nil {
		return "<nil>"
	}
	return fmt.Sprintf("%v", *value)
}

func TestOpenAIProviderTimings(t *testing.T) {
	tests := []struct {
		name           string
		timings        string
		wantPrompt     string
		wantPredicted  string
		wantQueue      string
		wantNilTimings bool
	}{
		{
			name:          "full object",
			timings:       `{"cache_n":0,"prompt_n":120,"prompt_ms":250.5,"prompt_per_second":479.0,"predicted_n":80,"predicted_ms":1600.2,"predicted_per_second":50.0,"queue_ms":12.5}`,
			wantPrompt:    "250.5",
			wantPredicted: "1600.2",
			wantQueue:     "12.5",
		},
		{
			name:           "missing",
			timings:        "",
			wantNilTimings: true,
		},
		{
			name:           "null",
			timings:        "null",
			wantNilTimings: true,
		},
		{
			name:           "wrong type",
			timings:        `"x"`,
			wantNilTimings: true,
		},
		{
			name:           "negative",
			timings:        `{"prompt_ms":-1,"predicted_ms":-5,"queue_ms":-2}`,
			wantNilTimings: true,
		},
		{
			name:          "partial object",
			timings:       `{"prompt_ms":250.5}`,
			wantPrompt:    "250.5",
			wantPredicted: "<nil>",
			wantQueue:     "<nil>",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			timingsField := ""
			if test.timings != "" {
				timingsField = `,"timings":` + test.timings
			}

			t.Run("generate", func(t *testing.T) {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(
						`{"model":"test-model","choices":[{"message":{"content":"hi"},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":2}` +
							timingsField + `}`,
					))
				}))
				defer server.Close()

				provider, err := NewOpenAICompatibleProvider(OpenAIConfig{BaseURL: server.URL})
				if err != nil {
					t.Fatal(err)
				}

				response, err := provider.Generate(context.Background(), Request{
					Model:  "test-model",
					Prompt: "hello",
				})
				if err != nil {
					t.Fatalf("Generate() error = %v", err)
				}

				checkTimings(t, response.Timings, test.wantNilTimings, test.wantPrompt, test.wantPredicted, test.wantQueue)
			})

			t.Run("stream", func(t *testing.T) {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "text/event-stream")
					_, _ = w.Write([]byte(
						"data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\n" +
							"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":5,\"completion_tokens\":2}" + timingsField + "}\n\n" +
							"data: [DONE]\n\n",
					))
				}))
				defer server.Close()

				provider, err := NewOpenAICompatibleProvider(OpenAIConfig{BaseURL: server.URL})
				if err != nil {
					t.Fatal(err)
				}

				stream, err := provider.Stream(context.Background(), Request{
					Model:  "test-model",
					Prompt: "hello",
				})
				if err != nil {
					t.Fatalf("Stream() error = %v", err)
				}

				defer stream.Close()
				var timings *ServerTimings
				for {
					event, err := stream.Recv()
					if err != nil {
						t.Fatalf("Recv() error = %v", err)
					}
					if event.Timings != nil {
						timings = event.Timings
					}
					if event.Done {
						break
					}
				}

				checkTimings(t, timings, test.wantNilTimings, test.wantPrompt, test.wantPredicted, test.wantQueue)
			})
		})
	}
}

func checkTimings(t *testing.T, timings *ServerTimings, wantNil bool, wantPrompt, wantPredicted, wantQueue string) {
	t.Helper()
	if wantNil {
		if timings != nil {
			t.Fatalf("Timings = %#v, want nil", timings)
		}
		return
	}
	if timings == nil {
		t.Fatal("Timings = nil, want timings")
	}
	if got := timingValue(timings.PromptMS); got != wantPrompt {
		t.Errorf("PromptMS = %s, want %s", got, wantPrompt)
	}
	if got := timingValue(timings.PredictedMS); got != wantPredicted {
		t.Errorf("PredictedMS = %s, want %s", got, wantPredicted)
	}
	if got := timingValue(timings.QueueMS); got != wantQueue {
		t.Errorf("QueueMS = %s, want %s", got, wantQueue)
	}
}
