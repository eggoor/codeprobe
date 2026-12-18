package examiner

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/eggoor/codeprobe/internal/execution"
	"github.com/eggoor/codeprobe/internal/inference"
	"github.com/eggoor/codeprobe/internal/model"
	"github.com/eggoor/codeprobe/internal/results"
	"github.com/eggoor/codeprobe/internal/scoring"
	"github.com/eggoor/codeprobe/internal/stack"
	"github.com/eggoor/codeprobe/internal/stack/csharp"
	"github.com/eggoor/codeprobe/internal/task"
)

type staticProvider struct {
	text string
}

func (p staticProvider) Models(context.Context) ([]inference.ModelInfo, error) {
	return []inference.ModelInfo{{ID: "fake"}}, nil
}

func (p staticProvider) Generate(context.Context, inference.Request) (inference.Response, error) {
	return inference.Response{Text: p.text, InputTokens: 10, OutputTokens: 20, FinishReason: "stop"}, nil
}

func (p staticProvider) Stream(context.Context, inference.Request) (inference.Stream, error) {
	return nil, errors.New("streaming is not used in this test")
}

type cancelingBackend struct {
	cancel context.CancelFunc
}

func (b cancelingBackend) Name() string                { return "test" }
func (b cancelingBackend) Check(context.Context) error { return nil }
func (b cancelingBackend) Details() map[string]string  { return map[string]string{} }
func (b cancelingBackend) Execute(context.Context, execution.CommandSpec) (execution.Result, error) {
	b.cancel()
	return execution.Result{ExitCode: 0}, nil
}

type scriptedBackend struct {
	calls   []execution.CommandSpec
	results map[string]execution.Result
}

func (b *scriptedBackend) Name() string                { return "test" }
func (b *scriptedBackend) Check(context.Context) error { return nil }
func (b *scriptedBackend) Details() map[string]string  { return map[string]string{} }
func (b *scriptedBackend) Execute(_ context.Context, spec execution.CommandSpec) (execution.Result, error) {
	b.calls = append(b.calls, spec)
	result := b.results[spec.Name]
	result.Name = spec.Name
	result.Command = spec.Command
	result.Backend = b.Name()
	return result, nil
}

func testAttemptRunner(provider inference.Provider, backend execution.Backend) *runner {
	registry := stack.NewRegistry()
	adapter := csharp.New()
	_ = registry.Register(adapter)
	resolver, _ := stack.NewResolver(registry, nil)
	resolved, _ := resolver.Resolve(context.Background(), stack.ResolveOptions{Selector: "csharp-dotnet@net10.0"})
	return &runner{
		opts:          Options{MaxTokens: 256, RequestTimeout: time.Minute},
		provider:      provider,
		backend:       backend,
		selectedModel: model.Model{ModelID: "fake"},
		resolved:      resolved,
		adapter:       adapter,
		record:        results.RunRecord{Settings: results.Settings{TargetFramework: "net10.0", Stack: &results.StackRecord{ID: string(resolved.Spec.ID), DisplayName: resolved.Spec.DisplayName, Version: "net10.0"}}},
	}
}

func TestAttemptTaskPropagatesParentCancellation(t *testing.T) {
	submission := "```csharp file=Program.cs\nConsole.WriteLine(1);\n```\n"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := testAttemptRunner(staticProvider{text: submission}, cancelingBackend{cancel: cancel})
	spec := task.Task{
		ID:           "task-cancel",
		Prompt:       "do it",
		Runs:         []task.RunSpec{{Name: "run", Command: "true"}},
		SourcePolicy: task.SourcePolicy{},
	}
	_, err := r.attemptTask(ctx, spec, "prompt", t.TempDir(), 1)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("attemptTask() error = %v, want context.Canceled", err)
	}
}

func TestAttemptTaskMarksSourcePolicyViolation(t *testing.T) {
	submission := "```csharp file=A.cs\na\n```\n```csharp file=B.cs\nb\n```\n"
	r := testAttemptRunner(staticProvider{text: submission}, cancelingBackend{cancel: func() {}})
	spec := task.Task{
		ID:     "task-policy",
		Prompt: "do it",
		Runs:   []task.RunSpec{{Name: "run", Command: "true"}},
		SourcePolicy: task.SourcePolicy{
			MaxFiles: 1,
		},
	}
	record, err := r.attemptTask(context.Background(), spec, "prompt", t.TempDir(), 1)
	if err != nil {
		t.Fatalf("attemptTask() error = %v", err)
	}
	if !record.outcome.PolicyViolated {
		t.Fatal("PolicyViolated = false, want true")
	}
	if len(record.outcome.PolicyMessages) == 0 {
		t.Fatal("PolicyMessages is empty")
	}
}

func TestAttemptTaskSkipsRunsWhenBuildFails(t *testing.T) {
	submission := "```csharp file=Program.cs\nConsole.WriteLine(1);\n```\n"
	backend := &scriptedBackend{
		results: map[string]execution.Result{
			"build": {ExitCode: 1},
			"run":   {ExitCode: 0},
		},
	}
	r := testAttemptRunner(staticProvider{text: submission}, backend)
	spec := task.Task{
		ID:             "task-build-fail",
		Prompt:         "do it",
		TimeoutSeconds: 10,
		Runs: []task.RunSpec{
			{Name: "run", Command: "true"},
			{Name: "second", Command: "true"},
		},
	}
	record, err := r.attemptTask(context.Background(), spec, "prompt", t.TempDir(), 1)
	if err != nil {
		t.Fatalf("attemptTask() error = %v", err)
	}
	if len(backend.calls) != 1 || backend.calls[0].Name != "build" {
		t.Fatalf("backend calls = %+v, want only the build command", backend.calls)
	}
	if record.outcome.BuildSucceeded {
		t.Fatal("BuildSucceeded = true, want false")
	}
	if len(record.outcome.Runs) != 0 {
		t.Errorf("Runs = %+v, want none after a failed build", record.outcome.Runs)
	}
	if record.outcome.Failure != scoring.FailureBuildError {
		t.Errorf("Failure = %q, want %q", record.outcome.Failure, scoring.FailureBuildError)
	}
}

func TestAttemptTaskClassifiesBuildTimeout(t *testing.T) {
	submission := "```csharp file=Program.cs\nConsole.WriteLine(1);\n```\n"
	backend := &scriptedBackend{
		results: map[string]execution.Result{
			"build": {ExitCode: -1, TimedOut: true},
			"run":   {ExitCode: 0},
		},
	}
	r := testAttemptRunner(staticProvider{text: submission}, backend)
	spec := task.Task{
		ID:             "task-build-timeout",
		Prompt:         "do it",
		TimeoutSeconds: 1,
		Runs:           []task.RunSpec{{Name: "run", Command: "true"}},
	}
	record, err := r.attemptTask(context.Background(), spec, "prompt", t.TempDir(), 1)
	if err != nil {
		t.Fatalf("attemptTask() error = %v", err)
	}
	if !record.outcome.TimedOut {
		t.Fatal("TimedOut = false, want true")
	}
	if len(backend.calls) != 1 || backend.calls[0].Name != "build" {
		t.Fatalf("backend calls = %+v, want only the build command", backend.calls)
	}
	if record.outcome.Failure != scoring.FailureTimeout {
		t.Errorf("Failure = %q, want %q", record.outcome.Failure, scoring.FailureTimeout)
	}
}

func TestExecuteTaskTimingUsesPrimaryAttempt(t *testing.T) {
	submission := "```csharp file=Program.cs\nConsole.WriteLine(1);\n```\n"
	backend := &scriptedBackend{
		results: map[string]execution.Result{
			"build": {ExitCode: 0, StdoutBytes: 10, StderrBytes: 2, Duration: time.Second},
			"run":   {ExitCode: 0, StdoutBytes: 5, StderrBytes: 3, Duration: 2 * time.Second},
		},
	}
	runDir, err := results.Create(t.TempDir(), "test-model", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	registry := stack.NewRegistry()
	adapter := csharp.New()
	if err := registry.Register(adapter); err != nil {
		t.Fatal(err)
	}
	resolver, err := stack.NewResolver(registry, nil)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := resolver.Resolve(context.Background(), stack.ResolveOptions{Selector: "csharp-dotnet@net10.0"})
	if err != nil {
		t.Fatal(err)
	}
	r := &runner{
		opts: Options{
			Attempts:       2,
			MaxTokens:      256,
			RequestTimeout: time.Minute,
		},
		provider:      staticProvider{text: submission},
		backend:       backend,
		selectedModel: model.Model{ModelID: "fake"},
		runDir:        runDir,
		resolved:      resolved,
		adapter:       adapter,
		record:        results.RunRecord{Settings: results.Settings{TargetFramework: "net10.0", Stack: &results.StackRecord{ID: string(resolved.Spec.ID), DisplayName: resolved.Spec.DisplayName, Version: "net10.0"}}},
	}
	zero := 0
	spec := task.Task{
		ID:             "task-timing",
		Title:          "Timing",
		Difficulty:     task.DifficultyEasy,
		StackID:        "csharp-dotnet",
		Prompt:         "do it",
		TimeoutSeconds: 30,
		BuildCommand:   "build",
		Runs: []task.RunSpec{{
			Name:    "run",
			Command: "run",
			Checks:  []task.Check{{Name: "exit", Type: task.CheckExitCode, ExitCode: &zero}},
		}},
	}
	run, err := r.executeTask(context.Background(), spec, 0)
	if err != nil {
		t.Fatalf("executeTask() error = %v", err)
	}
	timing := run.timing
	if timing.BuildS != 1 {
		t.Errorf("BuildS = %v, want 1 (primary attempt)", timing.BuildS)
	}
	if timing.RunS != 2 {
		t.Errorf("RunS = %v, want 2 (primary attempt)", timing.RunS)
	}
	if timing.StdoutBytes != 15 {
		t.Errorf("StdoutBytes = %d, want 15 (primary build+run)", timing.StdoutBytes)
	}
	if timing.StderrBytes != 5 {
		t.Errorf("StderrBytes = %d, want 5 (primary build+run)", timing.StderrBytes)
	}
	if len(timing.Attempts) != 2 {
		t.Errorf("attempts = %d, want 2", len(timing.Attempts))
	}
}
