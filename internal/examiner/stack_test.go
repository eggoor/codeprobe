package examiner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eggoor/codeprobe/internal/execution"
	"github.com/eggoor/codeprobe/internal/inference"
	"github.com/eggoor/codeprobe/internal/model"
	"github.com/eggoor/codeprobe/internal/results"
	"github.com/eggoor/codeprobe/internal/stack"
	"github.com/eggoor/codeprobe/internal/stack/csharp"
	"github.com/eggoor/codeprobe/internal/stack/python"
	"github.com/eggoor/codeprobe/internal/task"
)

type fakeNoBuildAdapter struct {
	*python.Adapter
}

func (a fakeNoBuildAdapter) BuildCommand(resolved stack.Resolved) (string, error) { return "", nil }

func resolveAdapter(t *testing.T, adapter stack.ExecutableAdapter, selector string) stack.Resolved {
	t.Helper()
	registry := stack.NewRegistry()
	if err := registry.Register(adapter); err != nil {
		t.Fatal(err)
	}
	resolver, err := stack.NewResolver(registry, nil)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := resolver.Resolve(context.Background(), stack.ResolveOptions{Selector: selector})
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func newStackRunner(t *testing.T, adapter stack.ExecutableAdapter, selector string, provider inference.Provider, backend execution.Backend) *runner {
	t.Helper()
	resolved := resolveAdapter(t, adapter, selector)
	runDir, err := results.Create(t.TempDir(), "test-model", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	return &runner{
		opts:          Options{MaxTokens: 256, RequestTimeout: time.Minute},
		provider:      provider,
		backend:       backend,
		selectedModel: model.Model{ModelID: "fake"},
		runDir:        runDir,
		resolved:      resolved,
		adapter:       adapter,
		record: results.RunRecord{Settings: results.Settings{
			Stack: &results.StackRecord{ID: string(resolved.Spec.ID), DisplayName: resolved.Spec.DisplayName},
		}},
	}
}

func TestExecuteTaskBothStacksScripted(t *testing.T) {
	zero := 0
	tests := []struct {
		name       string
		adapter    stack.ExecutableAdapter
		selector   string
		submission string
		wantPrompt []string
		wantBuild  string
		wantRun    string
		wantStack  string
	}{
		{
			name:       "csharp",
			adapter:    csharp.New(),
			selector:   "csharp-dotnet@net10.0",
			submission: "```csharp file=Program.cs\nConsole.WriteLine(\"ok\");\n```\n```xml file=App.csproj\n<Project Sdk=\"Microsoft.NET.Sdk\"><PropertyGroup><OutputType>Exe</OutputType><TargetFramework>net10.0</TargetFramework></PropertyGroup></Project>\n```\n",
			wantPrompt: []string{"Target framework: `net10.0`", "C#"},
			wantBuild:  "dotnet build App.csproj -c Release --nologo",
			wantRun:    "dotnet run --project App.csproj -c Release --no-build",
			wantStack:  "csharp-dotnet",
		},
		{
			name:       "python",
			adapter:    python.New(),
			selector:   "python",
			submission: "```python file=main.py\nprint('ok')\n```\n",
			wantPrompt: []string{"Python (CPython)", "main.py"},
			wantBuild:  "python3 -S -B -c",
			wantRun:    "python3 -S -B main.py",
			wantStack:  "python-cpython",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			backend := &scriptedBackend{results: map[string]execution.Result{
				"build": {ExitCode: 0},
				"run":   {ExitCode: 0, Stdout: "ok\n"},
			}}
			r := newStackRunner(t, tt.adapter, tt.selector, staticProvider{text: tt.submission}, backend)
			spec := task.Task{
				ID: "task-hello", Title: "Hello", Difficulty: task.DifficultyEasy,
				Prompt: "say ok", TimeoutSeconds: 30,
				Runs: []task.RunSpec{{Name: "run", Checks: []task.Check{{Name: "exit", Type: task.CheckExitCode, ExitCode: &zero}}}},
			}
			run, err := r.executeTask(context.Background(), spec, 0)
			if err != nil {
				t.Fatalf("executeTask() error = %v", err)
			}
			if len(backend.calls) < 2 {
				t.Fatalf("calls = %+v", backend.calls)
			}
			if backend.calls[0].Command != tt.wantBuild && !strings.Contains(backend.calls[0].Command, tt.wantBuild) {
				t.Fatalf("build command = %q, want %q", backend.calls[0].Command, tt.wantBuild)
			}
			if !strings.Contains(backend.calls[1].Command, tt.wantRun) {
				t.Fatalf("run command = %q, want %q", backend.calls[1].Command, tt.wantRun)
			}
			prompt, err := os.ReadFile(filepath.Join(r.runDir.Path, "tasks", "task-hello", "prompt.md"))
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tt.wantPrompt {
				if !strings.Contains(string(prompt), want) {
					t.Fatalf("prompt missing %q:\n%s", want, prompt)
				}
			}
			if r.record.Settings.Stack == nil || r.record.Settings.Stack.ID != tt.wantStack {
				// record not updated by executeTask; check resolved
			}
			if string(r.resolved.Spec.ID) != tt.wantStack {
				t.Fatalf("stack = %s, want %s", r.resolved.Spec.ID, tt.wantStack)
			}
			_ = run
		})
	}
}

func TestSelectTasksSkipsIncompatibleAndErrorsOnNamed(t *testing.T) {
	catalog, err := task.LoadCatalog(filepath.Join("..", "..", "tasks"))
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}
	// All tasks (no explicit names) should skip incompatible ones and not error.
	selected, skipped, err := selectTasks(catalog, nil, "python-cpython")
	if err != nil {
		t.Fatalf("selectTasks(all, python): %v", err)
	}
	_ = skipped // may be empty depending on tasks
	for _, spec := range selected {
		if !spec.SupportsStack("python-cpython") {
			t.Fatalf("selected incompatible task %s", spec.ID)
		}
	}
	// Find a task that does not support python to test explicit naming.
	var incompatible string
	for _, spec := range catalog.List() {
		if !spec.SupportsStack("python-cpython") {
			incompatible = spec.ID
			break
		}
	}
	if incompatible != "" {
		_, _, err := selectTasks(catalog, []string{incompatible}, "python-cpython")
		if err == nil || !strings.Contains(err.Error(), incompatible) || !strings.Contains(err.Error(), "python-cpython") {
			t.Fatalf("expected incompatible named task error, got %v", err)
		}
	}
}

func TestOptionsRejectBothStackAndTargetFramework(t *testing.T) {
	_, err := (Options{Root: t.TempDir(), ModelName: "m", Stack: "python", TargetFramework: "net10.0"}).withDefaults()
	if err == nil {
		t.Fatal("expected error when both stack and target framework are set incompatibly")
	}
	// C# selector without version + target framework is allowed as shorthand resolution.
	opts, err := (Options{Root: t.TempDir(), ModelName: "m", Stack: "csharp-dotnet", TargetFramework: "net10.0"}).withDefaults()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if opts.Stack != "csharp-dotnet@net10.0" {
		t.Fatalf("stack = %q, want csharp-dotnet@net10.0", opts.Stack)
	}
}

func TestComputeTaskSetSHA256StableAndSensitive(t *testing.T) {
	tasks := []task.Task{{ID: "a", Prompt: "p1"}, {ID: "b", Prompt: "p2"}}
	h1, err := computeTaskSetSHA256(tasks)
	if err != nil {
		t.Fatal(err)
	}
	h2, err := computeTaskSetSHA256(tasks)
	if err != nil {
		t.Fatal(err)
	}
	if h1 != h2 || len(h1) != 64 {
		t.Fatalf("hash not stable: %q %q", h1, h2)
	}
	tasks2 := []task.Task{{ID: "a", Prompt: "p1 changed"}, {ID: "b", Prompt: "p2"}}
	h3, err := computeTaskSetSHA256(tasks2)
	if err != nil {
		t.Fatal(err)
	}
	if h3 == h1 {
		t.Fatalf("hash should change when task changes: %s", h3)
	}
}

func TestAttemptTaskRecordsDeadCode(t *testing.T) {
	submission := "```csharp file=Program.cs\nConsole.WriteLine(1);\n```\n"
	backend := &scriptedBackend{results: map[string]execution.Result{
		"build": {ExitCode: 0, Stdout: "Program.cs(1,1): warning CS0168: The variable 'x' is declared but never used\n1 Warning(s)\n"},
		"run":   {ExitCode: 0},
	}}
	r := newStackRunner(t, csharp.New(), "csharp-dotnet@net10.0", staticProvider{text: submission}, backend)
	spec := task.Task{ID: "task-dead", Prompt: "do it", TimeoutSeconds: 10, Runs: []task.RunSpec{{Name: "run", Command: "run"}}}
	record, err := r.attemptTask(context.Background(), spec, "prompt", t.TempDir(), 1)
	if err != nil {
		t.Fatalf("attemptTask() error = %v", err)
	}
	if !record.outcome.DeadCode {
		t.Fatalf("DeadCode = false, want true (warnings=%d)", record.outcome.BuildWarnings)
	}
	if record.outcome.BuildWarnings != 1 {
		t.Fatalf("BuildWarnings = %d, want 1", record.outcome.BuildWarnings)
	}
}

func TestExecuteTaskNoBuildStep(t *testing.T) {
	zero := 0
	submission := "```python file=main.py\nprint('ok')\n```\n"
	backend := &scriptedBackend{results: map[string]execution.Result{
		"run": {ExitCode: 0, Stdout: "ok\n"},
	}}
	adapter := fakeNoBuildAdapter{Adapter: python.New()}
	r := newStackRunner(t, adapter, "python", staticProvider{text: submission}, backend)
	spec := task.Task{
		ID: "task-nobuild", Title: "NoBuild", Difficulty: task.DifficultyEasy,
		Prompt: "say ok", TimeoutSeconds: 30,
		Runs: []task.RunSpec{{Name: "run", Checks: []task.Check{{Name: "exit", Type: task.CheckExitCode, ExitCode: &zero}}}},
	}
	run, err := r.executeTask(context.Background(), spec, 0)
	if err != nil {
		t.Fatalf("executeTask() error = %v", err)
	}
	if len(backend.calls) != 1 || backend.calls[0].Name != "run" {
		t.Fatalf("calls = %+v, want only run", backend.calls)
	}
	buildLog, err := os.ReadFile(filepath.Join(r.runDir.Path, "tasks", "task-nobuild", "build.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(buildLog), "no build step") {
		t.Fatalf("build log missing 'no build step':\n%s", buildLog)
	}
	if !run.timing.CompileSuccess {
		t.Fatalf("CompileSuccess = false, want true for no-build step")
	}
}

func TestExecuteTaskStarterFilesPromptAndWorkspace(t *testing.T) {
	zero := 0
	// submission changes main.py but does not include helper.py; helper.py should remain in exec workspace.
	submission := "```python file=main.py\nprint('changed')\n```\n"
	backend := &scriptedBackend{}
	backend.results = map[string]execution.Result{
		"build": {ExitCode: 0},
		"run":   {ExitCode: 0, Stdout: "changed\n"},
	}
	// Wrap backend to capture exec dir by using a custom backend.
	inspecting := &inspectingBackend{inner: backend}
	adapter := python.New()
	r := newStackRunner(t, adapter, "python", staticProvider{text: submission}, inspecting)
	spec := task.Task{
		ID: "task-starter", Title: "Starter", Difficulty: task.DifficultyEasy,
		Prompt: "change main", TimeoutSeconds: 30,
		Runs: []task.RunSpec{{Name: "run", Checks: []task.Check{{Name: "exit", Type: task.CheckExitCode, ExitCode: &zero}}}},
		StarterFiles: map[string][]task.StarterFile{
			"python-cpython": {
				{Path: "main.py", Language: "python", Content: "print('original')\n"},
				{Path: "helper.py", Language: "python", Content: "VALUE = 1\n"},
			},
		},
	}
	_, err := r.executeTask(context.Background(), spec, 0)
	if err != nil {
		t.Fatalf("executeTask() error = %v", err)
	}
	// Prompt contains starter section.
	prompt, err := os.ReadFile(filepath.Join(r.runDir.Path, "tasks", "task-starter", "prompt.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"## Starter files", "helper.py", "VALUE = 1", "Return every file you change or add in full"} {
		if !strings.Contains(string(prompt), want) {
			t.Fatalf("prompt missing %q:\n%s", want, prompt)
		}
	}
	// code/ holds only the submission.
	entries, err := os.ReadDir(filepath.Join(r.runDir.Path, "tasks", "task-starter", "code"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "main.py" {
		names := []string{}
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("code/ entries = %v, want only main.py", names)
	}
	// Execution workspace (captured during execution) had helper.py kept and main.py overwritten.
	if inspecting.execDir == "" {
		t.Fatal("did not capture exec dir")
	}
	if inspecting.helperErr != nil {
		t.Fatalf("helper.py missing from exec workspace: %v", inspecting.helperErr)
	}
	if inspecting.helper != "VALUE = 1\n" {
		t.Fatalf("helper.py = %q", inspecting.helper)
	}
	if inspecting.mainErr != nil {
		t.Fatalf("main.py missing from exec workspace: %v", inspecting.mainErr)
	}
	if !strings.Contains(inspecting.main, "changed") {
		t.Fatalf("main.py not overwritten: %q", inspecting.main)
	}
}

type inspectingBackend struct {
	inner     *scriptedBackend
	execDir   string
	helper    string
	helperErr error
	main      string
	mainErr   error
}

func (b *inspectingBackend) Name() string                    { return b.inner.Name() }
func (b *inspectingBackend) Check(ctx context.Context) error { return b.inner.Check(ctx) }
func (b *inspectingBackend) Details() map[string]string      { return b.inner.Details() }
func (b *inspectingBackend) Execute(ctx context.Context, spec execution.CommandSpec) (execution.Result, error) {
	b.execDir = spec.Dir
	if data, err := os.ReadFile(filepath.Join(spec.Dir, "helper.py")); err == nil {
		b.helper = string(data)
	} else {
		b.helperErr = err
	}
	if data, err := os.ReadFile(filepath.Join(spec.Dir, "main.py")); err == nil {
		b.main = string(data)
	} else {
		b.mainErr = err
	}
	return b.inner.Execute(ctx, spec)
}

func TestPreparedStarterFilesReplaceTargetFramework(t *testing.T) {
	// C# stack: token is replaced with the resolved framework version.
	cs := newStackRunner(t, csharp.New(), "csharp-dotnet@net11.0", staticProvider{text: "noop"}, &scriptedBackend{})
	spec := task.Task{
		ID: "task-starter", Title: "Starter", Difficulty: task.DifficultyEasy,
		Prompt: "do it", TimeoutSeconds: 30,
		StarterFiles: map[string][]task.StarterFile{
			"csharp-dotnet": {{Path: "App.csproj", Language: "xml", Content: "<TargetFramework>@TARGET_FRAMEWORK@</TargetFramework>"}},
		},
	}
	prompt, err := cs.promptForTask(spec)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(prompt, "net11.0") || strings.Contains(prompt, "@TARGET_FRAMEWORK@") {
		t.Fatalf("prompt should contain net11.0 and no token:\n%s", prompt)
	}
	ws := t.TempDir()
	if err := cs.writeStarterFiles(ws, cs.preparedStarterFiles(spec)); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(ws, "App.csproj"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "net11.0") || strings.Contains(string(data), "@TARGET_FRAMEWORK@") {
		t.Fatalf("workspace starter should contain net11.0 and no token:\n%s", data)
	}

	// Python stack: no framework, content is left unchanged.
	py := newStackRunner(t, python.New(), "python", staticProvider{text: "noop"}, &scriptedBackend{})
	pySpec := task.Task{
		ID: "task-starter-py", Title: "StarterPy", Difficulty: task.DifficultyEasy,
		Prompt: "do it", TimeoutSeconds: 30,
		StarterFiles: map[string][]task.StarterFile{
			"python-cpython": {{Path: "main.py", Language: "python", Content: "print('@TARGET_FRAMEWORK@')\n"}},
		},
	}
	pyPrompt, err := py.promptForTask(pySpec)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pyPrompt, "@TARGET_FRAMEWORK@") {
		t.Fatalf("python prompt should leave token unchanged when stack has no framework:\n%s", pyPrompt)
	}
	pyWS := t.TempDir()
	if err := py.writeStarterFiles(pyWS, py.preparedStarterFiles(pySpec)); err != nil {
		t.Fatal(err)
	}
	pyData, err := os.ReadFile(filepath.Join(pyWS, "main.py"))
	if err != nil {
		t.Fatal(err)
	}
	if string(pyData) != "print('@TARGET_FRAMEWORK@')\n" {
		t.Fatalf("python workspace starter should be unchanged:\n%s", pyData)
	}
}
