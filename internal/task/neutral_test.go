package task

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func markdownTaskWithSections(starter string, execution string) string {
	parts := []string{`---
id: task-001-demo
title: Demo task
difficulty: trivial
language: neutral
timeout_seconds: 30
---
## Prompt

Write a program that exits with code 0.

## Requirements

- Follow the instructions.

## Acceptance Criteria

- The run succeeds.
`}
	parts = append(parts, "## Execution\n\n```json\n"+execution+"\n```\n")
	if starter != "" {
		parts = append(parts, "## Starter Files\n\n"+starter+"\n")
	}
	return strings.Join(parts, "")
}

func TestNeutralRunArgs(t *testing.T) {
	execution := `{
  "runs": [
    {
      "name": "run",
      "args": ["--verbose", "--output", "out.txt", ""],
      "checks": [{"name": "exit", "type": "exit_code", "exit_code": 0}]
    }
  ]
}`
	spec, err := ParseMarkdown([]byte(markdownTaskWithSections("", execution)), "task-001-demo.md")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"--verbose", "--output", "out.txt", ""}
	if !reflect.DeepEqual(spec.Runs[0].Args, want) {
		t.Errorf("Args = %#v, want %#v", spec.Runs[0].Args, want)
	}
	if spec.Runs[0].Command != "" {
		t.Errorf("Command = %q, want empty", spec.Runs[0].Command)
	}

	noArgs := `{
  "runs": [
    {
      "name": "run",
      "args": [],
      "checks": [{"name": "exit", "type": "exit_code", "exit_code": 0}]
    }
  ]
}`
	spec, err = ParseMarkdown([]byte(markdownTaskWithSections("", noArgs)), "task-001-demo.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.Runs[0].Args) != 0 {
		t.Errorf("Args = %#v, want none", spec.Runs[0].Args)
	}
}

func TestNeutralBuildOptional(t *testing.T) {
	execution := `{
  "runs": [
    {
      "name": "run",
      "args": ["--help"],
      "checks": [{"name": "exit", "type": "exit_code", "exit_code": 0}]
    }
  ]
}`
	spec, err := ParseMarkdown([]byte(markdownTaskWithSections("", execution)), "task-001-demo.md")
	if err != nil {
		t.Fatal(err)
	}
	if spec.BuildCommand != "" {
		t.Errorf("BuildCommand = %q, want empty", spec.BuildCommand)
	}

	emptyBuild := `{
  "build": {},
  "runs": [
    {
      "name": "run",
      "args": [],
      "checks": [{"name": "exit", "type": "exit_code", "exit_code": 0}]
    }
  ]
}`
	spec, err = ParseMarkdown([]byte(markdownTaskWithSections("", emptyBuild)), "task-001-demo.md")
	if err != nil {
		t.Fatal(err)
	}
	if spec.BuildCommand != "" {
		t.Errorf("BuildCommand = %q, want empty", spec.BuildCommand)
	}
}

func TestNeutralRejectsCommandWithArgsAndNulArg(t *testing.T) {
	tests := []struct {
		name string
		run  RunSpec
		want string
	}{
		{
			name: "command with args",
			run: RunSpec{
				Name:    "run",
				Command: "echo hi",
				Args:    []string{"hi"},
				Checks:  []Check{{Name: "exit", Type: CheckExitCode, ExitCode: intPtr(0)}},
			},
			want: "combined",
		},
		{
			name: "NUL in arg",
			run: RunSpec{
				Name:   "run",
				Args:   []string{"ok", "bad\x00arg"},
				Checks: []Check{{Name: "exit", Type: CheckExitCode, ExitCode: intPtr(0)}},
			},
			want: "NUL",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			spec := validTaskForValidation()
			spec.Runs = []RunSpec{test.run}
			err := Validate(spec)
			if err == nil {
				t.Fatal("expected validation error")
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Errorf("error %q does not contain %q", err, test.want)
			}
		})
	}
}

func TestValidateNeutralRawCommands(t *testing.T) {
	baseRun := RunSpec{
		Name:    "run",
		Command: "dotnet run",
		Checks:  []Check{{Name: "exit", Type: CheckExitCode, ExitCode: intPtr(0)}},
	}
	argRun := RunSpec{
		Name:   "run",
		Args:   []string{"--help"},
		Checks: []Check{{Name: "exit", Type: CheckExitCode, ExitCode: intPtr(0)}},
	}

	tests := []struct {
		name     string
		stackID  string
		build    string
		run      RunSpec
		wantText string
	}{
		{"auto raw run command", StackAuto, "", baseRun, "explicit stack_id"},
		{"empty stack raw run command", "", "", baseRun, "explicit stack_id"},
		{"auto build command", StackAuto, "dotnet build", argRun, "explicit stack_id"},
		{"explicit stack raw run command", "dotnet", "", baseRun, ""},
		{"explicit stack build command", "dotnet", "dotnet build", argRun, ""},
		{"auto neutral args", StackAuto, "", argRun, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			spec := validTaskForValidation()
			spec.StackID = test.stackID
			spec.BuildCommand = test.build
			spec.Runs = []RunSpec{test.run}
			err := ValidateNeutral(spec)
			if test.wantText == "" {
				if err != nil {
					t.Fatalf("unexpected ValidateNeutral error: %v", err)
				}
				if err := Validate(spec); err != nil {
					t.Fatalf("unexpected Validate error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("expected ValidateNeutral error")
			}
			if !strings.Contains(err.Error(), test.wantText) {
				t.Errorf("error %q does not contain %q", err, test.wantText)
			}
			// Validate now enforces neutral rules too.
			if err := Validate(spec); err == nil {
				t.Fatal("expected Validate error")
			} else if !strings.Contains(err.Error(), test.wantText) {
				t.Errorf("Validate error %q does not contain %q", err, test.wantText)
			}
		})
	}
}

func TestValidateExecutableAllowsNoBuildCommand(t *testing.T) {
	spec := validTaskForValidation()
	spec.Prompt = "Write a program."
	spec.Runs = []RunSpec{{
		Name:   "run",
		Args:   []string{"--version"},
		Checks: []Check{{Name: "exit", Type: CheckExitCode, ExitCode: intPtr(0)}},
	}}
	if err := ValidateExecutable(spec); err != nil {
		t.Fatalf("unexpected error without build command: %v", err)
	}
}

func TestParseStarterFiles(t *testing.T) {
	starter := "```go stack=go file=main.go\n" +
		"package main\n" +
		"\n" +
		"func main() {\n" +
		"\tprintln(\"## not a heading\")\n" +
		"}\n" +
		"```\n" +
		"\n" +
		"````python file=app.py stack=python\n" +
		"print(\"```\")\n" +
		"## still content\n" +
		"`````\n" +
		"\n" +
		"```go file=a.go stack=go\n" +
		"package a\n" +
		"```\n"
	execution := `{
  "runs": [
    {
      "name": "run",
      "args": [],
      "checks": [{"name": "exit", "type": "exit_code", "exit_code": 0}]
    }
  ]
}`
	spec, err := ParseMarkdown([]byte(markdownTaskWithSections(starter, execution)), "task-001-demo.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.StarterFiles) != 2 {
		t.Fatalf("StarterFiles stacks = %d, want 2", len(spec.StarterFiles))
	}
	wantGo := []StarterFile{
		{
			Path:     "a.go",
			Language: "go",
			Content:  "package a\n",
		},
		{
			Path:     "main.go",
			Language: "go",
			Content:  "package main\n\nfunc main() {\n\tprintln(\"## not a heading\")\n}\n",
		},
	}
	if !reflect.DeepEqual(spec.StarterFiles["go"], wantGo) {
		t.Errorf("go starter files = %#v, want %#v", spec.StarterFiles["go"], wantGo)
	}
	wantPython := []StarterFile{{
		Path:     "app.py",
		Language: "python",
		Content:  "print(\"```\")\n## still content\n",
	}}
	if !reflect.DeepEqual(spec.StarterFiles["python"], wantPython) {
		t.Errorf("python starter files = %#v, want %#v", spec.StarterFiles["python"], wantPython)
	}
	if got := spec.StarterFilesFor("go"); !reflect.DeepEqual(got, wantGo) {
		t.Errorf("StarterFilesFor(go) = %#v, want %#v", got, wantGo)
	}
	if got := spec.StarterFilesFor("missing"); got != nil {
		t.Errorf("StarterFilesFor(missing) = %#v, want nil", got)
	}
}

func TestSplitSectionsFenceAwareTildes(t *testing.T) {
	body := "## Prompt\n\n~~~text\n## Not A Heading\n~~~\n\n## Requirements\n\n- one\n"
	sections, err := splitSections(body)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := sections["not a heading"]; exists {
		t.Fatal("heading inside tilde fence was treated as a section")
	}
	if !strings.Contains(sections["prompt"], "## Not A Heading") {
		t.Errorf("prompt section lost fenced heading: %q", sections["prompt"])
	}
	if _, exists := sections["requirements"]; !exists {
		t.Fatal("section after tilde fence was not parsed")
	}
}

func TestParseStarterFilesErrors(t *testing.T) {
	execution := `{
  "runs": [
    {
      "name": "run",
      "args": [],
      "checks": [{"name": "exit", "type": "exit_code", "exit_code": 0}]
    }
  ]
}`
	tests := []struct {
		name    string
		starter string
		want    string
	}{
		{
			name:    "missing stack",
			starter: "```go file=main.go\npackage main\n```",
			want:    "stack",
		},
		{
			name:    "missing file",
			starter: "```go stack=go\npackage main\n```",
			want:    "file",
		},
		{
			name:    "unknown attribute",
			starter: "```go stack=go file=main.go extra=1\npackage main\n```",
			want:    "unknown",
		},
		{
			name:    "invalid stack",
			starter: "```go stack=Go file=main.go\npackage main\n```",
			want:    "canonical stack",
		},
		{
			name:    "invalid path",
			starter: "```go stack=go file=../main.go\npackage main\n```",
			want:    "path",
		},
		{
			name: "duplicate path case insensitive",
			starter: "```go stack=go file=Main.go\npackage main\n```\n" +
				"```go stack=go file=main.go\npackage other\n```",
			want: "duplicate",
		},
		{
			name:    "unterminated fence",
			starter: "```go stack=go file=main.go\npackage main\n",
			want:    "unterminated",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := ParseMarkdown(
				[]byte(markdownTaskWithSections(test.starter, execution)),
				"task-001-demo.md",
			)
			if err == nil {
				t.Fatal("expected parse error")
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Errorf("error %q does not contain %q", err, test.want)
			}
		})
	}
}

func TestSupportsStack(t *testing.T) {
	files := map[string][]StarterFile{
		"go":     {{Path: "main.go", Language: "go", Content: "package main\n"}},
		"python": {{Path: "app.py", Language: "python", Content: "print('hi')\n"}},
	}
	tests := []struct {
		name string
		task Task
		id   string
		want bool
	}{
		{"auto no starter files", Task{}, "go", true},
		{"explicit no starter files matching", Task{StackID: "go"}, "go", true},
		{"explicit no starter files other", Task{StackID: "go"}, "python", false},
		{"auto with starter matching", Task{StarterFiles: files}, "go", true},
		{"auto with starter other", Task{StarterFiles: files}, "node", false},
		{"explicit with starter matching", Task{StackID: "python", StarterFiles: files}, "python", true},
		{"explicit with starter other", Task{StackID: "python", StarterFiles: files}, "go", false},
		{"explicit absent starter", Task{StackID: "node", StarterFiles: files}, "node", false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.task.SupportsStack(test.id); got != test.want {
				t.Errorf("SupportsStack(%q) = %v, want %v", test.id, got, test.want)
			}
		})
	}
}

func TestNeutralTaskJSONRoundTrip(t *testing.T) {
	spec := validTaskForValidation()
	spec.StackID = StackAuto
	spec.Runs = []RunSpec{{
		Name:   "run",
		Args:   []string{"--verbose", "input.txt"},
		Checks: []Check{{Name: "exit", Type: CheckExitCode, ExitCode: intPtr(0)}},
	}}
	spec.StarterFiles = map[string][]StarterFile{
		"go": {{Path: "main.go", Language: "go", Content: "package main\n"}},
	}

	data, err := json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `"command"`) {
		t.Errorf("empty run command was serialized: %s", data)
	}
	var decoded Task
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(decoded.Runs, spec.Runs) {
		t.Errorf("runs = %#v, want %#v", decoded.Runs, spec.Runs)
	}
	if !reflect.DeepEqual(decoded.StarterFiles, spec.StarterFiles) {
		t.Errorf("starter files = %#v, want %#v", decoded.StarterFiles, spec.StarterFiles)
	}
}

func intPtr(value int) *int {
	return &value
}
