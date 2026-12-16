package metadata

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAuthenticatedServerProbes(t *testing.T) {
	const apiKey = "codeprobe-test-secret"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+apiKey {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/health":
			_, _ = w.Write([]byte(`{}`))
		case "/version":
			_, _ = w.Write([]byte(`{"version":"1.0","product":"test-server"}`))
		case "/props":
			_, _ = w.Write([]byte(`{}`))
		case "/metrics":
			_, _ = w.Write([]byte("metrics"))
		case "/v1/models":
			_, _ = w.Write([]byte(`{"data":[{"id":"test-model"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	metadata, evidence := CollectServer(context.Background(), ServerInput{
		BaseURL: server.URL + "/v1",
		APIKey:  apiKey,
		Client:  server.Client(),
	})

	if metadata.Observability.HealthOK == nil || !*metadata.Observability.HealthOK {
		t.Fatalf("authenticated health probe did not succeed; evidence: %s", evidence["health.txt"])
	}

	for name, data := range evidence {
		if strings.Contains(string(data), apiKey) {
			t.Errorf("%s exposes the API key", name)
		}
	}

	models, modelEvidence := ProbeServerModelList(
		context.Background(), server.Client(), server.URL+"/v1", apiKey,
	)
	if len(models) != 1 || stringValue(map[string]any(models[0]), "id") != "test-model" {
		t.Fatalf("unexpected model list: %#v", models)
	}
	if strings.Contains(string(modelEvidence), apiKey) {
		t.Fatal("model-list evidence exposes the API key")
	}
}
