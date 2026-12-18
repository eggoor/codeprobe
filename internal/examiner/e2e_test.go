//go:build darwin

package examiner

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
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
	taskDefinition := "---\n" +
		"id: task-002-hello-world\n" +
		"title: Hello world\n" +
		"difficulty: easy\n" +
		"language: any\n" +
		"timeout_seconds: 120\n" +
		"---\n" +
		"## Prompt\n\n" +
		"Create a command-line application that prints exactly `Hello, World!` followed by a newline.\n\n" +
		"## Requirements\n\n" +
		"- Provide a complete, self-contained submission that can be built and executed.\n" +
		"- Print the exact text `Hello, World!` followed by a newline.\n" +
		"- Terminate with exit code 0.\n" +
		"- Do not depend on third-party packages or external services.\n\n" +
		"## Acceptance Criteria\n\n" +
		"- The submission builds successfully.\n" +
		"- Standard output is exactly `Hello, World!` followed by a newline.\n" +
		"- The application exits with code 0.\n\n" +
		"## Execution\n\n" +
		"```json\n" +
		"{\n" +
		"  \"runs\": [\n" +
		"    {\n" +
		"      \"name\": \"hello\",\n" +
		"      \"timeout_seconds\": 30,\n" +
		"      \"checks\": [\n" +
		"        {\"name\": \"exit-code-zero\", \"type\": \"exit_code\", \"exit_code\": 0},\n" +
		"        {\"name\": \"stdout-greeting\", \"type\": \"stdout_exact\", \"value\": \"Hello, World!\\n\"}\n" +
		"      ]\n" +
		"    }\n" +
		"  ],\n" +
		"  \"source_policy\": {\n" +
		"    \"max_files\": 16,\n" +
		"    \"max_bytes\": 262144,\n" +
		"    \"forbid_package_references\": true\n" +
		"  }\n" +
		"}\n" +
		"```\n"
	write("tasks/task-002-hello-world.md", taskDefinition)
	write("models/fake-model/model.json", fmt.Sprintf(
		`{"name":"fake-model","provider":"openai-compatible","model_id":"fake-model","base_url":%q}`,
		server.URL+"/v1",
	))

	report, err := Run(context.Background(), Options{
		Root:           root,
		ModelName:      "fake-model",
		TaskIDs:        []string{"task-002-hello-world"},
		Attempts:       1,
		MaxTokens:      2048,
		Streaming:      true,
		StreamingSet:   true,
		Stack:          "csharp-dotnet@net11.0",
		BackendName:    "sandbox-exec",
		Warmup:         true,
		ResultsRoot:    filepath.Join(root, "results"),
		Harness:        "codeprobe-test",
		HarnessVersion: "0.0.0",
	})
	if err != nil {
		t.Fatalf("Run() error = %v (run dir %s)", err, report.RunDir)
	}
	if report.Record == nil || report.Record.Scores == nil {
		t.Fatal("run produced no scores")
	}
	if report.Record.Scores.PassAt1 != 1 {
		buildLog, _ := os.ReadFile(filepath.Join(report.RunDir, "tasks", "task-002-hello-world", "build.log"))
		testLog, _ := os.ReadFile(filepath.Join(report.RunDir, "tasks", "task-002-hello-world", "test.log"))
		notes, _ := os.ReadFile(filepath.Join(report.RunDir, "tasks", "task-002-hello-world", "notes.md"))
		t.Fatalf("pass@1 = %v, want 1\nbuild:\n%s\ntest:\n%s\nnotes:\n%s", report.Record.Scores.PassAt1, buildLog, testLog, notes)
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

const fakePythonSubmission = "```python file=main.py\nprint(\"Hello, World!\")\n```\n"

func fakePythonInferenceServer(t *testing.T) *httptest.Server {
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
	mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":    "chatcmpl-1",
			"model": "fake-model",
			"choices": []map[string]any{{
				"index":         0,
				"message":       map[string]any{"role": "assistant", "content": fakePythonSubmission},
				"finish_reason": "stop",
			}},
			"usage": map[string]any{
				"prompt_tokens": 120, "completion_tokens": 20, "total_tokens": 140,
			},
		})
	})
	return httptest.NewServer(mux)
}

func TestEndToEndPythonRun(t *testing.T) {
	if os.Getenv("CODPROBE_E2E_TEST") == "" {
		t.Skip("set CODPROBE_E2E_TEST=1 to run the end-to-end sandbox benchmark")
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not found")
	}
	server := fakePythonInferenceServer(t)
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
		t.Fatal(err)
	}
	write("tasks/task-002-hello-world.md", string(taskDefinition))
	write("models/fake-model/model.json", fmt.Sprintf(
		`{"name":"fake-model","provider":"openai-compatible","model_id":"fake-model","base_url":%q}`,
		server.URL+"/v1",
	))

	report, err := Run(context.Background(), Options{
		Root:           root,
		ModelName:      "fake-model",
		TaskIDs:        []string{"task-002-hello-world"},
		Attempts:       1,
		MaxTokens:      2048,
		Streaming:      false,
		StreamingSet:   true,
		Stack:          "python",
		BackendName:    "sandbox-exec",
		Warmup:         false,
		ResultsRoot:    filepath.Join(root, "results"),
		Harness:        "codeprobe-test",
		HarnessVersion: "0.0.0",
	})
	if err != nil {
		t.Fatalf("Run() error = %v (run dir %s)", err, report.RunDir)
	}
	if report.Record == nil || report.Record.Scores == nil {
		t.Fatal("run produced no scores")
	}
	if report.Record.Scores.PassAt1 != 1 {
		buildLog, _ := os.ReadFile(filepath.Join(report.RunDir, "tasks", "task-002-hello-world", "build.log"))
		testLog, _ := os.ReadFile(filepath.Join(report.RunDir, "tasks", "task-002-hello-world", "test.log"))
		notes, _ := os.ReadFile(filepath.Join(report.RunDir, "tasks", "task-002-hello-world", "notes.md"))
		t.Fatalf("pass@1 = %v, want 1\nbuild:\n%s\ntest:\n%s\nnotes:\n%s", report.Record.Scores.PassAt1, buildLog, testLog, notes)
	}
	if report.Record.Settings.Stack == nil || report.Record.Settings.Stack.ID != "python-cpython" {
		t.Fatalf("stack = %+v, want python-cpython", report.Record.Settings.Stack)
	}
	validation := results.ValidateRun(report.RunDir)
	if !validation.Valid {
		t.Fatalf("ValidateRun() errors: %v", validation.Errors)
	}
}
