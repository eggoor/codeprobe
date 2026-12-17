package metadata

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newExaminerTestServer(t *testing.T, product, version string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("/version", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"product":"` + product + `","version":"` + version + `"}`))
	})
	mux.HandleFunc("/props", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	})
	mux.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("# HELP test metric\ntest_metric 1\n"))
	})
	mux.HandleFunc("/v1/models", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"id":"test-model"}]}`))
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func TestCollectExaminerServerUnavailableRecordsNullsReasonsAndEvidence(t *testing.T) {
	server, raw := CollectExaminerServer(context.Background(), ExaminerServerInput{
		TesteeBaseURL: "http://testee.invalid/v1",
	})
	if server.Software.Product != nil || server.API.BaseURL != nil || server.Shared.Shared != nil {
		t.Fatalf("unavailable examiner metadata contains invented values: %+v", server)
	}
	for _, field := range []string{"software.product", "api.base_url", "shared.shared"} {
		if strings.TrimSpace(server.Missing[field]) == "" {
			t.Errorf("missing reason was not recorded for %q", field)
		}
	}
	if len(server.Evidence) != 1 || server.Evidence[0] != "raw/server/examiner/status.txt" {
		t.Fatalf("evidence = %v, want raw/server/examiner/status.txt", server.Evidence)
	}
	if _, ok := raw["examiner/status.txt"]; !ok {
		t.Fatalf("raw evidence keys = %v, want examiner/status.txt", raw)
	}
	if len(raw) != 1 {
		t.Fatalf("raw evidence unexpectedly contains testee probes: %v", raw)
	}
	if !strings.Contains(string(raw["examiner/status.txt"]), "no examiner inference server endpoint") {
		t.Fatalf("status evidence does not explain the missing endpoint: %s", raw["examiner/status.txt"])
	}
}

func TestCollectExaminerServerProbesItsOwnEndpoint(t *testing.T) {
	testee := newExaminerTestServer(t, "testee-product", "1.0")
	examiner := newExaminerTestServer(t, "examiner-product", "2.0")

	server, raw := CollectExaminerServer(context.Background(), ExaminerServerInput{
		BaseURL:       examiner.URL + "/v1",
		Client:        examiner.Client(),
		TesteeBaseURL: testee.URL + "/v1",
	})
	if server.Software.Product == nil || *server.Software.Product != "examiner-product" {
		t.Fatalf("software.product = %v, want examiner-product", server.Software.Product)
	}
	if server.Software.Version == nil || *server.Software.Version != "2.0" {
		t.Fatalf("software.version = %v, want 2.0", server.Software.Version)
	}
	if server.Shared.Shared != nil {
		t.Fatalf("shared.shared = %v, want null when endpoints differ", *server.Shared.Shared)
	}
	if server.Missing["shared.shared"] == "" {
		t.Fatal("missing reason for shared.shared was not recorded")
	}
	if _, ok := raw["examiner/health.txt"]; !ok {
		t.Fatalf("raw evidence keys = %v, want examiner/health.txt", raw)
	}
	if _, ok := raw["health.txt"]; ok {
		t.Fatalf("examiner evidence was not namespaced: %v", raw)
	}
	for _, path := range server.Evidence {
		if !strings.HasPrefix(path, "raw/server/examiner/") {
			t.Errorf("evidence path %q is not namespaced below raw/server/examiner", path)
		}
	}
}

func TestCollectExaminerServerMarksSharedConfiguredEndpoint(t *testing.T) {
	shared := newExaminerTestServer(t, "shared-product", "3.0")
	baseURL := shared.URL + "/v1"

	server, _ := CollectExaminerServer(context.Background(), ExaminerServerInput{
		BaseURL:       baseURL,
		Client:        shared.Client(),
		TesteeBaseURL: baseURL,
	})
	if server.Shared.Shared == nil || !*server.Shared.Shared {
		t.Fatalf("shared.shared = %v, want true for identical configured endpoints", server.Shared.Shared)
	}
	if !strings.Contains(server.Shared.Note, "same configured endpoint") {
		t.Errorf("shared note does not explain the shared endpoint: %q", server.Shared.Note)
	}
	if len(server.Shared.Evidence) == 0 {
		t.Error("shared.evidence is empty")
	}
	if _, ok := server.Missing["shared.shared"]; ok {
		t.Error("shared.shared is recorded as missing even though the configured endpoint is shared")
	}
}
