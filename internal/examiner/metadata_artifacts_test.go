package examiner

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eggoor/codeprobe/internal/metadata"
	"github.com/eggoor/codeprobe/internal/results"
	"github.com/eggoor/codeprobe/internal/scoring"
)

func newMetadataTestServer(t *testing.T, product, version string) *httptest.Server {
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
		_, _ = w.Write([]byte(`{"data":[{"id":"fake-model"}]}`))
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func newMetadataTestWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	modelDir := filepath.Join(root, "models", "fake-model")
	if err := os.MkdirAll(modelDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(modelDir, "model.json"), []byte(
		`{"name":"fake-model","provider":"openai-compatible","model_id":"fake-model"}`,
	), 0o644); err != nil {
		t.Fatal(err)
	}
	taskDefinition, err := os.ReadFile(filepath.Join("..", "..", "tasks", "task-001-minimal-noop.md"))
	if err != nil {
		t.Fatalf("read task definition: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, "tasks"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "tasks", "task-001-minimal-noop.md"), taskDefinition, 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func runMetadataOnly(t *testing.T, root string, options Options) Report {
	t.Helper()
	options.Root = root
	options.ModelName = "fake-model"
	options.TaskIDs = []string{"task-001-minimal-noop"}
	options.ResultsRoot = filepath.Join(root, "results")
	options.BackendName = "invalid-backend"
	report, err := Run(context.Background(), options)
	if err == nil {
		t.Fatal("Run() unexpectedly succeeded with an invalid execution backend")
	}
	if report.RunDir == "" {
		t.Fatal("Run() did not create a run directory")
	}
	return report
}

func readServerMetadata(t *testing.T, runDir, relative string) metadata.ServerMetadata {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(runDir, filepath.FromSlash(relative)))
	if err != nil {
		t.Fatalf("read %s: %v", relative, err)
	}
	var server metadata.ServerMetadata
	if err := json.Unmarshal(data, &server); err != nil {
		t.Fatalf("decode %s: %v", relative, err)
	}
	return server
}

func readEnvironmentMetadata(t *testing.T, runDir, relative string) metadata.Environment {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(runDir, filepath.FromSlash(relative)))
	if err != nil {
		t.Fatalf("read %s: %v", relative, err)
	}
	var environment metadata.Environment
	if err := json.Unmarshal(data, &environment); err != nil {
		t.Fatalf("decode %s: %v", relative, err)
	}
	return environment
}

func TestRunWritesIndependentExaminerServerMetadata(t *testing.T) {
	testeeServer := newMetadataTestServer(t, "testee-product", "1.0")
	examinerServer := newMetadataTestServer(t, "examiner-product", "2.0")
	root := newMetadataTestWorkspace(t)

	report := runMetadataOnly(t, root, Options{
		StreamingSet:    true,
		BaseURL:         testeeServer.URL + "/v1",
		ExaminerBaseURL: examinerServer.URL + "/v1",
	})

	testee := readServerMetadata(t, report.RunDir, "testee/server.json")
	examiner := readServerMetadata(t, report.RunDir, "examiner/server.json")
	if testee.Software.Product == nil || *testee.Software.Product != "testee-product" {
		t.Fatalf("testee product = %v, want testee-product", testee.Software.Product)
	}
	if examiner.Software.Product == nil || *examiner.Software.Product != "examiner-product" {
		t.Fatalf("examiner product = %v, want examiner-product", examiner.Software.Product)
	}
	if examiner.Software.Version == nil || *examiner.Software.Version != "2.0" {
		t.Fatalf("examiner version = %v, want 2.0", examiner.Software.Version)
	}
	if testee.Software.Product != nil && examiner.Software.Product != nil &&
		*examiner.Software.Product == *testee.Software.Product {
		t.Fatal("examiner/server.json duplicated the testee server metadata")
	}
	for name, server := range map[string]metadata.ServerMetadata{"testee": testee, "examiner": examiner} {
		if server.Shared.Shared != nil {
			t.Errorf("%s shared.shared = %v, want null for distinct configured endpoints", name, *server.Shared.Shared)
		}
	}
	if strings.TrimSpace(examiner.Missing["shared.shared"]) == "" {
		t.Error("examiner missing reason for shared.shared was not recorded")
	}
	examinerEnv := readEnvironmentMetadata(t, report.RunDir, "examiner/environment.json")
	if examinerEnv.Network.Endpoint == nil || *examinerEnv.Network.Endpoint != examinerServer.URL+"/v1" {
		t.Errorf("examiner environment endpoint = %v, want %s", examinerEnv.Network.Endpoint, examinerServer.URL+"/v1")
	}
	for _, relative := range []string{
		"raw/server/health.txt",
		"raw/server/version.txt",
		"raw/server/examiner/health.txt",
		"raw/server/examiner/version.txt",
	} {
		if _, err := os.Stat(filepath.Join(report.RunDir, filepath.FromSlash(relative))); err != nil {
			t.Errorf("evidence %s is missing: %v", relative, err)
		}
	}
	summary, err := os.ReadFile(filepath.Join(report.RunDir, "summary.md"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(summary), "mirrors `testee/server.json`") {
		t.Fatal("summary still claims examiner/server.json mirrors testee/server.json")
	}
}

func TestRunMarksSharedExaminerEndpoint(t *testing.T) {
	shared := newMetadataTestServer(t, "shared-product", "3.0")
	root := newMetadataTestWorkspace(t)
	baseURL := shared.URL + "/v1"

	report := runMetadataOnly(t, root, Options{
		StreamingSet:    true,
		BaseURL:         baseURL,
		ExaminerBaseURL: baseURL,
	})

	testee := readServerMetadata(t, report.RunDir, "testee/server.json")
	examiner := readServerMetadata(t, report.RunDir, "examiner/server.json")
	for name, server := range map[string]metadata.ServerMetadata{"testee": testee, "examiner": examiner} {
		if server.Shared.Shared == nil || !*server.Shared.Shared {
			t.Errorf("%s shared.shared = %v, want true for identical configured endpoints", name, server.Shared.Shared)
		}
		if len(server.Shared.Evidence) == 0 {
			t.Errorf("%s shared evidence is empty", name)
		}
	}
	if _, err := os.Stat(filepath.Join(report.RunDir, "raw", "server", "examiner", "health.txt")); err != nil {
		t.Errorf("examiner evidence is missing: %v", err)
	}
}

func TestRunWritesUnavailableExaminerServerMetadataAsNullWithReason(t *testing.T) {
	testeeServer := newMetadataTestServer(t, "testee-product", "1.0")
	root := newMetadataTestWorkspace(t)

	report := runMetadataOnly(t, root, Options{
		StreamingSet: true,
		BaseURL:      testeeServer.URL + "/v1",
	})

	testee := readServerMetadata(t, report.RunDir, "testee/server.json")
	examiner := readServerMetadata(t, report.RunDir, "examiner/server.json")
	if testee.Software.Product == nil || *testee.Software.Product != "testee-product" {
		t.Fatalf("testee product = %v, want testee-product", testee.Software.Product)
	}
	if examiner.Software.Product != nil || examiner.API.BaseURL != nil || examiner.Shared.Shared != nil {
		t.Fatalf("unavailable examiner metadata contains invented or copied values: %+v", examiner)
	}
	for _, field := range []string{"software.product", "api.base_url", "shared.shared"} {
		if strings.TrimSpace(examiner.Missing[field]) == "" {
			t.Errorf("missing reason was not recorded for %q", field)
		}
	}
	if len(examiner.Evidence) == 0 || examiner.Evidence[0] != "raw/server/examiner/status.txt" {
		t.Fatalf("examiner evidence = %v, want raw/server/examiner/status.txt", examiner.Evidence)
	}
	examinerEnv := readEnvironmentMetadata(t, report.RunDir, "examiner/environment.json")
	if examinerEnv.Network.Endpoint != nil {
		t.Errorf("examiner environment endpoint = %v, want null when no examiner endpoint is configured", *examinerEnv.Network.Endpoint)
	}
	if strings.TrimSpace(examinerEnv.Missing["network.endpoint"]) == "" {
		t.Error("examiner environment is missing a reason for the unavailable endpoint")
	}
	if _, err := os.Stat(filepath.Join(report.RunDir, "raw", "server", "examiner", "status.txt")); err != nil {
		t.Errorf("examiner status evidence is missing: %v", err)
	}
}

func TestRenderSummaryReportsExaminerServerSharing(t *testing.T) {
	shared := true
	r := &runner{
		opts: Options{Attempts: 1, TargetFramework: "net10.0"},
		record: results.RunRecord{
			ModelName:    "fake-model",
			ModelDir:     "models/fake-model",
			StartedAtUTC: "2026-12-17T00:00:00Z",
		},
		examinerServer: metadata.ServerMetadata{
			Shared: metadata.ServerShared{Shared: &shared},
		},
		serverMetadata: metadata.ServerMetadata{
			Shared: metadata.ServerShared{Shared: &shared},
		},
	}
	summary := r.renderSummary(scoring.QualityReport{})
	if !strings.Contains(summary, "same configured inference endpoint") {
		t.Error("summary does not report shared examiner/testee endpoint")
	}
	if strings.Contains(summary, "mirrors") {
		t.Error("summary still claims examiner/server.json mirrors testee/server.json")
	}

	r.examinerServer = metadata.ServerMetadata{}
	r.serverMetadata = metadata.ServerMetadata{}
	summary = r.renderSummary(scoring.QualityReport{})
	if !strings.Contains(summary, "examiner inference server endpoint was not configured") {
		t.Error("summary does not explain missing examiner server metadata")
	}
}

func TestWriteMetadataArtifactsPropagatesExaminerServerFailure(t *testing.T) {
	runDir, err := results.Create(t.TempDir(), "fake-model", time.Now())
	if err != nil {
		t.Fatalf("create run directory: %v", err)
	}
	blocked := filepath.Join(runDir.Path, "examiner", "server.json")
	if err := os.MkdirAll(blocked, 0o755); err != nil {
		t.Fatalf("create blocking directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(blocked, "keep"), []byte("x"), 0o644); err != nil {
		t.Fatalf("populate blocking directory: %v", err)
	}

	r := &runner{runDir: runDir}
	err = r.writeMetadataArtifacts(metadata.ExaminerModel{})
	if err == nil {
		t.Fatal("writeMetadataArtifacts() succeeded despite a blocked examiner/server.json")
	}
	if !strings.Contains(err.Error(), "examiner/server.json") {
		t.Fatalf("writeMetadataArtifacts() error = %v, want examiner/server.json context", err)
	}
}
