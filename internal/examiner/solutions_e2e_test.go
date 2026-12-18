//go:build darwin

package examiner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/eggoor/codeprobe/internal/scoring"
	"github.com/eggoor/codeprobe/internal/stack/builtin"
	"github.com/eggoor/codeprobe/internal/task"
)

func hasTool(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func csharpTargetFramework(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("dotnet", "--list-sdks").Output()
	if err != nil {
		t.Fatalf("list dotnet sdks: %v", err)
	}
	sdks := string(out)
	has10 := false
	has11 := false
	for _, line := range strings.Split(sdks, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "10.") {
			has10 = true
		}
		if strings.HasPrefix(line, "11.") {
			has11 = true
		}
	}
	switch {
	case has10:
		return "net10.0"
	case has11:
		return "net11.0"
	default:
		t.Skipf("no supported .NET SDK found (need 10 or 11):\n%s", sdks)
		return ""
	}
}

func fenceFor(content string) string {
	fence := "```"
	for strings.Contains(content, fence) {
		fence += "`"
	}
	return fence
}

func renderSolution(taskID, stackID, targetFramework string) (string, error) {
	files, err := solutionFiles(taskID, stackID)
	if err != nil {
		return "", err
	}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)

	var b strings.Builder
	for _, name := range names {
		content := files[name]
		if name == "App.csproj" {
			content = strings.ReplaceAll(content, "@TARGET_FRAMEWORK@", targetFramework)
		}
		fence := fenceFor(content)
		b.WriteString(fence)
		if strings.HasSuffix(name, ".py") {
			b.WriteString("python")
		} else if strings.HasSuffix(name, ".cs") {
			b.WriteString("csharp")
		} else if strings.HasSuffix(name, ".xml") || strings.HasSuffix(name, ".csproj") {
			b.WriteString("xml")
		}
		b.WriteString(" file=")
		b.WriteString(name)
		b.WriteString("\n")
		b.WriteString(content)
		if !strings.HasSuffix(content, "\n") {
			b.WriteString("\n")
		}
		b.WriteString(fence)
		b.WriteString("\n\n")
	}
	return b.String(), nil
}

func solutionFiles(taskID, stackID string) (map[string]string, error) {
	dir := solutionDir(taskID, stackID)
	files := make(map[string]string)
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}

func solutionServer(t *testing.T, catalog *task.Catalog, stackID, targetFramework string) *httptest.Server {
	t.Helper()
	type solution struct {
		prompt string
		id     string
		body   string
	}
	var solutions []solution
	for _, spec := range catalog.List() {
		if !spec.SupportsStack(stackID) {
			continue
		}
		body, err := renderSolution(spec.ID, stackID, targetFramework)
		if err != nil {
			t.Fatalf("render solution for %s/%s: %v", spec.ID, stackID, err)
		}
		solutions = append(solutions, solution{prompt: spec.Prompt, id: spec.ID, body: body})
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/v1/models", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"object": "list",
			"data":   []map[string]any{{"id": "fake-model", "object": "model", "owned_by": "codeprobe-test"}},
		})
	})
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
			Prompt string `json:"prompt"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var haystack strings.Builder
		for _, m := range body.Messages {
			haystack.WriteString(m.Content)
			haystack.WriteString("\n")
		}
		haystack.WriteString(body.Prompt)
		text := haystack.String()
		content := ""
		matched := ""
		for _, sol := range solutions {
			if strings.Contains(text, sol.prompt) {
				if matched != "" && matched != sol.id {
					http.Error(w, fmt.Sprintf("request matched multiple tasks: %s and %s", matched, sol.id), http.StatusBadRequest)
					return
				}
				matched = sol.id
				content = sol.body
			}
		}
		if matched == "" {
			http.Error(w, "no task prompt matched request", http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":    "chatcmpl-" + matched,
			"model": "fake-model",
			"choices": []map[string]any{{
				"index":         0,
				"message":       map[string]any{"role": "assistant", "content": content},
				"finish_reason": "stop",
			}},
			"usage": map[string]any{"prompt_tokens": 100, "completion_tokens": 100, "total_tokens": 200},
		})
	})
	return httptest.NewServer(mux)
}

func writeWorkspace(t *testing.T, root string, taskFiles []string) {
	t.Helper()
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
	repo := repoRoot(t)
	for _, name := range taskFiles {
		data, err := os.ReadFile(filepath.Join(repo, "tasks", name))
		if err != nil {
			t.Fatal(err)
		}
		write(filepath.Join("tasks", name), string(data))
	}
}

func TestReferenceSolutions(t *testing.T) {
	if os.Getenv("CODPROBE_E2E_TEST") == "" {
		t.Skip("set CODPROBE_E2E_TEST=1 to run the end-to-end sandbox benchmark")
	}

	catalog := loadRepoCatalog(t)
	registry, err := builtin.Registry()
	if err != nil {
		t.Fatalf("builtin registry: %v", err)
	}

	for _, adapter := range registry.List() {
		adapter := adapter
		stackID := string(adapter.Info().StackID)
		t.Run(stackID, func(t *testing.T) {
			var stackSelector string
			var targetFramework string
			switch stackID {
			case "python-cpython":
				if !hasTool("python3") {
					t.Skip("python3 not found")
				}
				stackSelector = "python"
			case "csharp-dotnet":
				if !hasTool("dotnet") {
					t.Skip("dotnet not found")
				}
				targetFramework = csharpTargetFramework(t)
				stackSelector = "csharp-dotnet@" + targetFramework
			default:
				t.Fatalf("no toolchain check configured for stack %s", stackID)
			}

			var taskIDs []string
			for _, spec := range catalog.List() {
				if spec.SupportsStack(stackID) {
					taskIDs = append(taskIDs, spec.ID)
				}
			}
			if len(taskIDs) == 0 {
				t.Fatal("no supported tasks found")
			}

			server := solutionServer(t, catalog, stackID, targetFramework)
			defer server.Close()

			root := t.TempDir()
			taskFiles := make([]string, 0, len(taskIDs))
			for _, id := range taskIDs {
				taskFiles = append(taskFiles, id+".md")
			}
			writeWorkspace(t, root, taskFiles)
			// model config
			modelDir := filepath.Join(root, "models", "fake-model")
			if err := os.MkdirAll(modelDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(modelDir, "model.json"), []byte(fmt.Sprintf(
				`{"name":"fake-model","provider":"openai-compatible","model_id":"fake-model","base_url":%q}`,
				server.URL+"/v1",
			)), 0o644); err != nil {
				t.Fatal(err)
			}

			report, err := Run(context.Background(), Options{
				Root:           root,
				ModelName:      "fake-model",
				TaskIDs:        taskIDs,
				Attempts:       1,
				MaxTokens:      2048,
				Streaming:      false,
				StreamingSet:   true,
				Stack:          stackSelector,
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
				t.Fatalf("run produced no scores (run dir %s)", report.RunDir)
			}

			var failures []string
			scoresByID := make(map[string]scoring.TaskScore)
			for _, id := range taskIDs {
				data, err := os.ReadFile(filepath.Join(report.RunDir, "tasks", id, "score.json"))
				if err != nil {
					failures = append(failures, fmt.Sprintf("%s: read score.json: %v", id, err))
					continue
				}
				var ts scoring.TaskScore
				if err := json.Unmarshal(data, &ts); err != nil {
					failures = append(failures, fmt.Sprintf("%s: parse score.json: %v", id, err))
					continue
				}
				scoresByID[id] = ts
				if !ts.Passed {
					failures = append(failures, fmt.Sprintf("%s: not passed (failure=%s checks=%d/%d)", id, ts.Failure, ts.PassedChecks, ts.TotalChecks))
				}
				if ts.PassedChecks != ts.TotalChecks {
					failures = append(failures, fmt.Sprintf("%s: checks %d/%d", id, ts.PassedChecks, ts.TotalChecks))
				}
				if ts.Components.Acceptance != 70 {
					failures = append(failures, fmt.Sprintf("%s: acceptance %.2f != 70", id, ts.Components.Acceptance))
				}
				if ts.Components.Contract != 10 {
					failures = append(failures, fmt.Sprintf("%s: contract %.2f != 10", id, ts.Components.Contract))
				}
				if ts.Components.Quality != 10 {
					failures = append(failures, fmt.Sprintf("%s: quality %.2f != 10", id, ts.Components.Quality))
				}
			}

			if len(failures) > 0 {
				var buf bytes.Buffer
				fmt.Fprintf(&buf, "reference solution failures for stack %s:\n", stackID)
				for _, f := range failures {
					fmt.Fprintf(&buf, "  - %s\n", f)
				}
				fmt.Fprintf(&buf, "\nscore table:\n")
				fmt.Fprintf(&buf, "%-35s %-6s %-7s %-6s %-10s %-10s %-8s %-8s %s\n", "task", "pass", "checks", "score", "accept", "contract", "quality", "effic", "failure")
				for _, id := range taskIDs {
					ts := scoresByID[id]
					fmt.Fprintf(&buf, "%-35s %-6v %d/%-5d %-6.2f %-10.2f %-10.2f %-8.2f %-8.2f %s\n",
						id, ts.Passed, ts.PassedChecks, ts.TotalChecks, ts.Score,
						ts.Components.Acceptance, ts.Components.Contract, ts.Components.Quality, ts.Components.Efficiency,
						ts.Failure)
					if !ts.Passed || ts.Components.Quality != 10 || ts.Components.Contract != 10 || ts.Components.Acceptance != 70 {
						notes, _ := os.ReadFile(filepath.Join(report.RunDir, "tasks", id, "notes.md"))
						buildLog, _ := os.ReadFile(filepath.Join(report.RunDir, "tasks", id, "build.log"))
						testLog, _ := os.ReadFile(filepath.Join(report.RunDir, "tasks", id, "test.log"))
						if len(notes) > 0 {
							fmt.Fprintf(&buf, "  notes:\n%s\n", indent(string(notes), "    "))
						}
						if len(buildLog) > 0 {
							fmt.Fprintf(&buf, "  build.log:\n%s\n", indent(tail(string(buildLog), 40), "    "))
						}
						if len(testLog) > 0 {
							fmt.Fprintf(&buf, "  test.log:\n%s\n", indent(tail(string(testLog), 40), "    "))
						}
					}
				}
				t.Fatal(buf.String())
			}
		})
	}
}

func indent(s, prefix string) string {
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return ""
	}
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = prefix + line
	}
	return strings.Join(lines, "\n")
}

func tail(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) <= n {
		return strings.Join(lines, "\n")
	}
	return strings.Join(lines[len(lines)-n:], "\n")
}

func renderStarterFiles(files []task.StarterFile) string {
	var b strings.Builder
	for _, file := range files {
		fence := fenceFor(file.Content)
		b.WriteString(fence)
		if file.Language != "" {
			b.WriteString(file.Language)
		}
		b.WriteString(" file=")
		b.WriteString(file.Path)
		b.WriteString("\n")
		b.WriteString(file.Content)
		if !strings.HasSuffix(file.Content, "\n") {
			b.WriteString("\n")
		}
		b.WriteString(fence)
		b.WriteString("\n\n")
	}
	return b.String()
}

func TestStarterFilesAloneFail(t *testing.T) {
	if os.Getenv("CODPROBE_E2E_TEST") == "" {
		t.Skip("set CODPROBE_E2E_TEST=1 to run the end-to-end sandbox benchmark")
	}

	catalog := loadRepoCatalog(t)
	type starterCase struct {
		spec    task.Task
		stackID string
	}
	var cases []starterCase
	for _, spec := range catalog.List() {
		for stackID, files := range spec.StarterFiles {
			if len(files) == 0 {
				continue
			}
			cases = append(cases, starterCase{spec: spec, stackID: stackID})
		}
	}
	if len(cases) == 0 {
		// No tasks with starter files; passes trivially.
		return
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.spec.ID+"/"+tc.stackID, func(t *testing.T) {
			var stackSelector string
			var targetFramework string
			switch tc.stackID {
			case "python-cpython":
				if !hasTool("python3") {
					t.Skip("python3 not found")
				}
				stackSelector = "python"
			case "csharp-dotnet":
				if !hasTool("dotnet") {
					t.Skip("dotnet not found")
				}
				targetFramework = csharpTargetFramework(t)
				stackSelector = "csharp-dotnet@" + targetFramework
			default:
				t.Fatalf("no toolchain check configured for stack %s", tc.stackID)
			}

			files := tc.spec.StarterFilesFor(tc.stackID)
			if targetFramework != "" {
				replaced := make([]task.StarterFile, len(files))
				for i, file := range files {
					file.Content = strings.ReplaceAll(file.Content, "@TARGET_FRAMEWORK@", targetFramework)
					replaced[i] = file
				}
				files = replaced
			}
			answer := renderStarterFiles(files)
			mux := http.NewServeMux()
			mux.HandleFunc("/v1/models", func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"object": "list",
					"data":   []map[string]any{{"id": "fake-model", "object": "model", "owned_by": "codeprobe-test"}},
				})
			})
			mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(`{"status":"ok"}`))
			})
			mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"id":    "chatcmpl-starter",
					"model": "fake-model",
					"choices": []map[string]any{{
						"index":         0,
						"message":       map[string]any{"role": "assistant", "content": answer},
						"finish_reason": "stop",
					}},
					"usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 10, "total_tokens": 20},
				})
			})
			server := httptest.NewServer(mux)
			defer server.Close()

			root := t.TempDir()
			writeWorkspace(t, root, []string{tc.spec.ID + ".md"})
			modelDir := filepath.Join(root, "models", "fake-model")
			if err := os.MkdirAll(modelDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(modelDir, "model.json"), []byte(fmt.Sprintf(
				`{"name":"fake-model","provider":"openai-compatible","model_id":"fake-model","base_url":%q}`,
				server.URL+"/v1",
			)), 0o644); err != nil {
				t.Fatal(err)
			}

			report, err := Run(context.Background(), Options{
				Root:           root,
				ModelName:      "fake-model",
				TaskIDs:        []string{tc.spec.ID},
				Attempts:       1,
				MaxTokens:      2048,
				Streaming:      false,
				StreamingSet:   true,
				Stack:          stackSelector,
				BackendName:    "sandbox-exec",
				Warmup:         false,
				ResultsRoot:    filepath.Join(root, "results"),
				Harness:        "codeprobe-test",
				HarnessVersion: "0.0.0",
			})
			if err != nil {
				t.Fatalf("Run() error = %v (run dir %s)", err, report.RunDir)
			}
			if report.Record == nil {
				t.Fatalf("run produced no record (run dir %s)", report.RunDir)
			}
			data, err := os.ReadFile(filepath.Join(report.RunDir, "tasks", tc.spec.ID, "score.json"))
			if err != nil {
				t.Fatalf("read score.json: %v", err)
			}
			var ts scoring.TaskScore
			if err := json.Unmarshal(data, &ts); err != nil {
				t.Fatalf("parse score.json: %v", err)
			}
			if ts.Components.Contract < 4 {
				notes, _ := os.ReadFile(filepath.Join(report.RunDir, "tasks", tc.spec.ID, "notes.md"))
				buildLog, _ := os.ReadFile(filepath.Join(report.RunDir, "tasks", tc.spec.ID, "build.log"))
				t.Fatalf("starter files did not build for %s/%s (contract %.2f)\nnotes:\n%s\nbuild:\n%s", tc.spec.ID, tc.stackID, ts.Components.Contract, notes, buildLog)
			}
			if ts.PassedChecks >= ts.TotalChecks {
				notes, _ := os.ReadFile(filepath.Join(report.RunDir, "tasks", tc.spec.ID, "notes.md"))
				testLog, _ := os.ReadFile(filepath.Join(report.RunDir, "tasks", tc.spec.ID, "test.log"))
				t.Fatalf("starter files passed all checks for %s/%s (%d/%d)\nnotes:\n%s\ntest:\n%s", tc.spec.ID, tc.stackID, ts.PassedChecks, ts.TotalChecks, notes, testLog)
			}
		})
	}
}
