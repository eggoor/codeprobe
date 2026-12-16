//go:build darwin

package examiner

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eggoor/codeprobe/internal/results"
)

const fakeSubmission = "```xml file=App.csproj\n" +
	"<Project Sdk=\"Microsoft.NET.Sdk\">\n" +
	"  <PropertyGroup>\n" +
	"    <OutputType>Exe</OutputType>\n" +
	"    <TargetFramework>net11.0</TargetFramework>\n" +
	"    <ImplicitUsings>enable</ImplicitUsings>\n" +
	"  </PropertyGroup>\n" +
	"</Project>\n" +
	"```\n\n" +
	"```csharp file=Program.cs\n" +
	"Console.WriteLine(\"Hello, World!\");\n" +
	"```\n"

func fakeInferenceServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/models", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"object": "list",
			"data": []map[string]any{{
				"id":       "fake-model",
				"object":   "model",
				"owned_by": "codeprobe-test",
			}},
		})
	})
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("/props", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"model_path":"/models/fake.gguf","n_ctx":4096}`))
	})
	mux.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("# HELP fake metric\nfake_metric 1\n"))
	})
	mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Stream bool `json:"stream"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if !body.Stream {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":    "chatcmpl-1",
				"model": "fake-model",
				"choices": []map[string]any{{
					"index":         0,
					"message":       map[string]any{"role": "assistant", "content": fakeSubmission},
					"finish_reason": "stop",
				}},
				"usage": map[string]any{
					"prompt_tokens": 120, "completion_tokens": 80, "total_tokens": 200,
				},
			})
			return
		}
		writer := w.Header()
		writer.Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		send := func(payload string) {
			fmt.Fprintf(w, "data: %s\n\n", payload)
			if flusher != nil {
				flusher.Flush()
			}
		}
		half := len(fakeSubmission) / 2
		first := map[string]any{
			"id": "chatcmpl-1", "model": "fake-model",
			"choices": []map[string]any{{
				"index":         0,
				"delta":         map[string]any{"role": "assistant", "content": fakeSubmission[:half]},
				"finish_reason": nil,
			}},
		}
		second := map[string]any{
			"id": "chatcmpl-1", "model": "fake-model",
			"choices": []map[string]any{{
				"index":         0,
				"delta":         map[string]any{"content": fakeSubmission[half:]},
				"finish_reason": "stop",
			}},
		}
		usage := map[string]any{
			"id": "chatcmpl-1", "model": "fake-model",
			"choices": []map[string]any{},
			"usage": map[string]any{
				"prompt_tokens": 120, "completion_tokens": 80, "total_tokens": 200,
			},
		}
		for _, chunk := range []map[string]any{first, second, usage} {
			data, _ := json.Marshal(chunk)
			send(string(data))
		}
		send("[DONE]")
	})
	return httptest.NewServer(mux)
}

func TestEndToEndRun(t *testing.T) {
	if os.Getenv("CODPROBE_E2E_TEST") == "" {
		t.Skip("set CODPROBE_E2E_TEST=1 to run the end-to-end sandbox benchmark")
	}
	server := fakeInferenceServer(t)
	defer server.Close()

	root := t.TempDir()
	write := func(relative, content string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("AGENTS.md", "test workspace")
	write("go.mod", "module test")
	for _, name := range []string{"cmd/codeprobe", "internal", "results"} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(name)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	taskDefinition, err := os.ReadFile(filepath.Join("..", "..", "tasks", "task-002-hello-world.md"))
	if err != nil {
		t.Fatalf("read task definition: %v", err)
	}
	write("tasks/task-002-hello-world.md", string(taskDefinition))
	write("models/fake-model/model.json", fmt.Sprintf(
		`{"name":"fake-model","provider":"openai-compatible","model_id":"fake-model","base_url":%q}`,
		server.URL+"/v1",
	))

	report, err := Run(context.Background(), Options{
		Root:            root,
		ModelName:       "fake-model",
		TaskIDs:         []string{"task-002-hello-world"},
		Attempts:        1,
		MaxTokens:       2048,
		Streaming:       true,
		StreamingSet:    true,
		TargetFramework: "net11.0",
		BackendName:     "sandbox-exec",
		Warmup:          true,
		ResultsRoot:     filepath.Join(root, "results"),
		Harness:         "codeprobe-test",
		HarnessVersion:  "0.0.0",
	})
	if err != nil {
		t.Fatalf("Run() error = %v (run dir %s)", err, report.RunDir)
	}
	if report.Record == nil || report.Record.Scores == nil {
		t.Fatal("run produced no scores")
	}
	if report.Record.Scores.PassAt1 != 1 {
		t.Errorf("pass@1 = %v, want 1", report.Record.Scores.PassAt1)
	}
	if report.Record.Scores.TestScore != 100 {
		buildLog, _ := os.ReadFile(filepath.Join(report.RunDir, "tasks", "task-002-hello-world", "build.log"))
		testLog, _ := os.ReadFile(filepath.Join(report.RunDir, "tasks", "task-002-hello-world", "test.log"))
		notes, _ := os.ReadFile(filepath.Join(report.RunDir, "tasks", "task-002-hello-world", "notes.md"))
		t.Fatalf("test score = %v, want 100\ntasks: %+v\nbuild:\n%s\ntest:\n%s\nnotes:\n%s",
			report.Record.Scores.TestScore, report.Record.Derived, buildLog, testLog, notes)
	}
	if report.Record.Warmup == nil || !report.Record.Warmup.Performed {
		t.Error("warm-up was not recorded")
	}

	validation := results.ValidateRun(report.RunDir)
	if !validation.Valid {
		t.Fatalf("ValidateRun() errors: %v", validation.Errors)
	}
	for _, name := range []string{
		"run.json", "summary.md", "metadata-score.json",
		"tasks/task-002-hello-world/prompt.md",
		"tasks/task-002-hello-world/response.md",
		"tasks/task-002-hello-world/build.log",
		"tasks/task-002-hello-world/test.log",
		"tasks/task-002-hello-world/timing.json",
		"tasks/task-002-hello-world/score.json",
		"tasks/task-002-hello-world/notes.md",
		"tasks/task-002-hello-world/code/Program.cs",
	} {
		if _, err := os.Stat(filepath.Join(report.RunDir, filepath.FromSlash(name))); err != nil {
			t.Errorf("artifact %s is missing: %v", name, err)
		}
	}
	summary, err := os.ReadFile(filepath.Join(report.RunDir, "summary.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(summary), "fake-model") {
		t.Error("summary does not name the model")
	}
}
