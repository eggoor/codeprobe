package validator

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eggoor/codeprobe/internal/stack/builtin"
	"github.com/eggoor/codeprobe/internal/task"
)

func toPtr[T any](v T) *T {
	return &v
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func createWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "AGENTS.md"), "test")
	writeFile(t, filepath.Join(root, "go.mod"), "module test")
	for _, name := range []string{"cmd/codeprobe", "internal", "models", "tasks", "results"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

const validTask = `---
id: task-001-demo
title: Demo task
difficulty: trivial
language: csharp
timeout_seconds: 30
---
## Prompt

Write a program that exits with code 0.

## Requirements

- Build the project.

## Acceptance Criteria

- The build succeeds.

## Execution

` + "```json" + `
{
  "runs": [
    {
      "name": "run",
      "checks": [
        {"name": "exit", "type": "exit_code", "exit_code": 0},
        {"name": "empty", "type": "stdout_equals", "value": ""}
      ]
    }
  ]
}
` + "```" + `
`

func TestValidateWorkspaceAcceptsCompleteLayout(t *testing.T) {
	root := createWorkspace(t)
	writeFile(t, filepath.Join(root, "tasks", "task-001-demo.md"), validTask)
	writeFile(t, filepath.Join(root, "models", "url.txt"), "http://127.0.0.1:8080\n")
	if err := os.MkdirAll(filepath.Join(root, "models", "demo-model"), 0o755); err != nil {
		t.Fatal(err)
	}

	report, err := ValidateWorkspace(root)
	if err != nil {
		t.Fatalf("ValidateWorkspace() error = %v", err)
	}
	if !report.Valid() {
		t.Fatalf("report is invalid: %s", ReportText(report))
	}
	if report.TaskCount != 1 || report.ModelCount != 1 || report.Checks != 2 {
		t.Errorf("counts = tasks %d, models %d, checks %d", report.TaskCount, report.ModelCount, report.Checks)
	}
}

func TestValidateWorkspaceRejectsBrokenTask(t *testing.T) {
	root := createWorkspace(t)
	writeFile(t, filepath.Join(root, "tasks", "task-001-demo.md"), strings.Replace(
		validTask, `"exit_code": 0`, `"exit_code": 999`, 1))

	report, err := ValidateWorkspace(root)
	if err != nil {
		t.Fatalf("ValidateWorkspace() error = %v", err)
	}
	if report.Valid() {
		t.Fatal("report is valid, want errors")
	}
	if report.Errors == 0 {
		t.Fatal("no errors were recorded")
	}
}

func TestTaskTableOrdersByDifficulty(t *testing.T) {
	table := TaskTable([]task.Task{
		{ID: "task-002-easy", Difficulty: task.DifficultyEasy, Title: "B"},
		{ID: "task-001-trivial", Difficulty: task.DifficultyTrivial, Title: "A"},
	})
	if !strings.Contains(table, "task-001-trivial") || !strings.Contains(table, "task-002-easy") {
		t.Fatalf("table missing rows:\n%s", table)
	}
	if strings.Index(table, "task-001-trivial") > strings.Index(table, "task-002-easy") {
		t.Fatalf("table is not ordered from easy to hard:\n%s", table)
	}
}

func TestValidateTaskStackIDs(t *testing.T) {
	registry, err := builtin.Registry()
	if err != nil {
		t.Fatalf("failed to get builtin registry: %v", err)
	}

	tests := []struct {
		name         string
		spec         task.Task
		wantErrors   int
		wantMessages []string
	}{
		{
			name: "stack_id python-cpython (no stack issue)",
			spec: task.Task{
				StackID:           "python-cpython",
				EvaluationProfile: "default",
				Runs: []task.RunSpec{
					{
						Name: "run",
						Checks: []task.Check{
							{Name: "exit", Type: task.CheckExitCode, ExitCode: toPtr(0)},
						},
					},
				},
			},
			wantErrors:   0,
			wantMessages: nil,
		},
		{
			name: "stack_id python (alias message)",
			spec: task.Task{
				StackID:           "python",
				EvaluationProfile: "default",
				Runs: []task.RunSpec{
					{
						Name: "run",
						Checks: []task.Check{
							{Name: "exit", Type: task.CheckExitCode, ExitCode: toPtr(0)},
						},
					},
				},
			},
			wantErrors: 1,
			wantMessages: []string{
				`stack_id "python" is an alias; use the canonical ID "python-cpython"`,
			},
		},
		{
			name: "stack_id cobol (not registered)",
			spec: task.Task{
				StackID:           "cobol",
				EvaluationProfile: "default",
				Runs: []task.RunSpec{
					{
						Name: "run",
						Checks: []task.Check{
							{Name: "exit", Type: task.CheckExitCode, ExitCode: toPtr(0)},
						},
					},
				},
			},
			wantErrors: 1,
			wantMessages: []string{
				`stack_id "cobol" is not a registered stack`,
			},
		},
		{
			name: "starter files for csharp-dotnet (no stack issue)",
			spec: task.Task{
				StarterFiles: map[string][]task.StarterFile{
					"csharp-dotnet": {
						{Path: "main.cs", Language: "csharp", Content: "code"},
					},
				},
				EvaluationProfile: "default",
				Runs: []task.RunSpec{
					{
						Name: "run",
						Checks: []task.Check{
							{Name: "exit", Type: task.CheckExitCode, ExitCode: toPtr(0)},
						},
					},
				},
			},
			wantErrors:   0,
			wantMessages: nil,
		},
		{
			name: "starter files for python (alias message)",
			spec: task.Task{
				StarterFiles: map[string][]task.StarterFile{
					"python": {
						{Path: "main.py", Language: "python", Content: "code"},
					},
				},
				EvaluationProfile: "default",
				Runs: []task.RunSpec{
					{
						Name: "run",
						Checks: []task.Check{
							{Name: "exit", Type: task.CheckExitCode, ExitCode: toPtr(0)},
						},
					},
				},
			},
			wantErrors: 1,
			wantMessages: []string{
				`starter files stack "python" is an alias; use the canonical ID "python-cpython"`,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			issues := validateTask(tt.spec, registry)
			if len(issues) != tt.wantErrors {
				t.Errorf("validateTask() errors = %d, want %d", len(issues), tt.wantErrors)
				t.Logf("issues: %v", issues)
			}
			for i, msg := range tt.wantMessages {
				if i >= len(issues) {
					t.Errorf("validateTask() missing message %q", msg)
					continue
				}
				if issues[i].Message != msg {
					t.Errorf("validateTask() message[%d] = %q, want %q", i, issues[i].Message, msg)
				}
			}
		})
	}
}
