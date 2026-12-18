package examiner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eggoor/codeprobe/internal/execution"
	"github.com/eggoor/codeprobe/internal/inference"
	"github.com/eggoor/codeprobe/internal/measurement"
	"github.com/eggoor/codeprobe/internal/model"
	"github.com/eggoor/codeprobe/internal/results"
	"github.com/eggoor/codeprobe/internal/scoring"
	"github.com/eggoor/codeprobe/internal/stack"
	"github.com/eggoor/codeprobe/internal/stack/csharp"
	"github.com/eggoor/codeprobe/internal/task"
)

const retrySubmission = "```csharp file=Program.cs\nConsole.WriteLine(1);\n```\n"

type scriptedStep struct {
	response  inference.Response
	err       error
	events    []inference.StreamEvent
	streamErr error
}

type scriptedProvider struct {
	steps []scriptedStep
	calls int
}

func (p *scriptedProvider) Models(context.Context) ([]inference.ModelInfo, error) {
	return []inference.ModelInfo{{ID: "fake"}}, nil
}

func (p *scriptedProvider) next() (scriptedStep, error) {
	if p.calls >= len(p.steps) {
		p.calls++
		return scriptedStep{}, errors.New("unexpected inference call")
	}
	step := p.steps[p.calls]
	p.calls++
	return step, nil
}

func (p *scriptedProvider) Generate(context.Context, inference.Request) (inference.Response, error) {
	step, err := p.next()
	if err != nil {
		return inference.Response{}, err
	}
	return step.response, step.err
}

func (p *scriptedProvider) Stream(context.Context, inference.Request) (inference.Stream, error) {
	step, err := p.next()
	if err != nil {
		return nil, err
	}
	return &scriptedStream{events: step.events, err: step.streamErr}, nil
}

type scriptedStream struct {
	events []inference.StreamEvent
	err    error
	index  int
}

func (s *scriptedStream) Recv() (inference.StreamEvent, error) {
	if s.index < len(s.events) {
		event := s.events[s.index]
		s.index++
		return event, nil
	}
	if s.err != nil {
		return inference.StreamEvent{}, s.err
	}
	return inference.StreamEvent{Done: true}, nil
}

func (s *scriptedStream) Close() error { return nil }

func zeroRetryDelays(t *testing.T) {
	t.Helper()
	previous := requestRetryDelays
	requestRetryDelays = []time.Duration{0, 0, 0}
	t.Cleanup(func() { requestRetryDelays = previous })
}

func newRetryRunner(t *testing.T, provider inference.Provider, opts Options) *runner {
	t.Helper()
	if opts.RequestTimeout == 0 {
		opts.RequestTimeout = time.Minute
	}
	if opts.TargetFramework == "" {
		opts.TargetFramework = "net10.0"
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
	return &runner{
		opts:     opts,
		provider: provider,
		backend: &scriptedBackend{results: map[string]execution.Result{
			"build": {ExitCode: 0},
			"run":   {ExitCode: 0},
		}},
		selectedModel: model.Model{ModelID: "fake"},
		runDir:        runDir,
		resolved:      resolved,
		adapter:       adapter,
		record:        results.RunRecord{Settings: results.Settings{TargetFramework: "net10.0", Stack: &results.StackRecord{ID: string(resolved.Spec.ID), DisplayName: resolved.Spec.DisplayName, Version: "net10.0"}}},
	}
}

func retryTask(id string) task.Task {
	zero := 0
	return task.Task{
		ID:             id,
		Title:          "Retry",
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
}

func TestRetryWiringRetriesRateLimitedRequests(t *testing.T) {
	zeroRetryDelays(t)
	provider := &scriptedProvider{steps: []scriptedStep{
		{err: inference.ErrRateLimited},
		{err: inference.ErrRateLimited},
		{response: inference.Response{Text: retrySubmission, InputTokens: 11, OutputTokens: 22, FinishReason: "stop"}},
	}}
	r := newRetryRunner(t, provider, Options{})

	run, err := r.executeTask(context.Background(), retryTask("task-retry"), 0)
	if err != nil {
		t.Fatalf("executeTask() error = %v", err)
	}
	if provider.calls != 3 {
		t.Fatalf("provider calls = %d, want 3", provider.calls)
	}
	timing := run.timing
	if timing.Retries != 2 {
		t.Errorf("Retries = %d, want 2", timing.Retries)
	}
	if len(timing.Requests) != 3 {
		t.Fatalf("len(Requests) = %d, want 3", len(timing.Requests))
	}
	for index, request := range timing.Requests {
		if request.RequestIndex != index {
			t.Errorf("Requests[%d].RequestIndex = %d, want %d", index, request.RequestIndex, index)
		}
	}
	for index := 0; index < 2; index++ {
		request := timing.Requests[index]
		if request.Success {
			t.Errorf("Requests[%d].Success = true, want false", index)
		}
		if request.PromptTokens != 0 || request.CompletionTokens != 0 || request.ReasoningTokens != 0 ||
			request.CachedPromptTokens != 0 || request.TotalTokens != 0 {
			t.Errorf("Requests[%d] tokens = %+v, want all zero", index, request)
		}
		if request.TokenSource != measurement.TokenSourceUnavailable {
			t.Errorf("Requests[%d].TokenSource = %q, want %q", index, request.TokenSource, measurement.TokenSourceUnavailable)
		}
		if request.Error == "" {
			t.Errorf("Requests[%d].Error is empty", index)
		}
	}
	if timing.PromptTokens != 11 || timing.CompletionTokens != 22 || timing.TotalTokens != 33 {
		t.Errorf("token totals = %d/%d/%d, want 11/22/33", timing.PromptTokens, timing.CompletionTokens, timing.TotalTokens)
	}
	if timing.ReasoningTokens != 0 || timing.CachedPromptTokens != 0 {
		t.Errorf("extra token totals = %d/%d, want 0/0", timing.ReasoningTokens, timing.CachedPromptTokens)
	}
	if timing.TokenSource != measurement.TokenSourceServer {
		t.Errorf("TokenSource = %q, want %q", timing.TokenSource, measurement.TokenSourceServer)
	}
	if len(timing.RequestWallMS) != len(timing.Requests) {
		t.Errorf("len(RequestWallMS) = %d, want %d", len(timing.RequestWallMS), len(timing.Requests))
	}
	if len(timing.Attempts) != 1 || len(timing.Attempts[0].Requests) != 3 {
		t.Errorf("Attempts = %+v, want one attempt with 3 requests", timing.Attempts)
	}
	if r.retries != 2 {
		t.Errorf("r.retries = %d, want 2", r.retries)
	}

	notesBytes, err := os.ReadFile(filepath.Join(r.runDir.Path, "tasks", "task-retry", "notes.md"))
	if err != nil {
		t.Fatal(err)
	}
	notes := string(notesBytes)
	for _, want := range []string{"retried request `0`", "retried request `1`", inference.ErrRateLimited.Error()} {
		if !strings.Contains(notes, want) {
			t.Errorf("notes.md does not contain %q:\n%s", want, notes)
		}
	}
	response, err := os.ReadFile(filepath.Join(r.runDir.Path, "tasks", "task-retry", "response.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(response) != retrySubmission {
		t.Errorf("response.md = %q, want %q", string(response), retrySubmission)
	}
}

func TestRetryWiringPersistentUnavailableStopsTask(t *testing.T) {
	zeroRetryDelays(t)
	unavailable := fmt.Errorf("server down: %w", inference.ErrUnavailable)
	provider := &scriptedProvider{steps: []scriptedStep{
		{err: unavailable},
		{err: unavailable},
		{err: unavailable},
		{err: unavailable},
	}}
	r := newRetryRunner(t, provider, Options{})

	_, err := r.executeTask(context.Background(), retryTask("task-down"), 0)
	if err == nil {
		t.Fatal("executeTask() error = nil, want infrastructure error")
	}
	if !errors.Is(err, inference.ErrUnavailable) {
		t.Fatalf("errors.Is(error, ErrUnavailable) = false for %v", err)
	}
	if !strings.Contains(err.Error(), "task-down") {
		t.Errorf("error = %q, want it to name task-down", err)
	}
	if provider.calls != 4 {
		t.Fatalf("provider calls = %d, want 4", provider.calls)
	}
	reliability := r.record.Reliability
	if reliability.Requests != 4 || reliability.Failures != 4 || reliability.Retries != 3 || reliability.Successes != 0 {
		t.Errorf("Reliability = %+v, want 4 requests, 4 failures, 3 retries", reliability)
	}
	if len(r.requests) != 4 {
		t.Errorf("len(r.requests) = %d, want 4", len(r.requests))
	}
	if r.retries != 3 {
		t.Errorf("r.retries = %d, want 3", r.retries)
	}
	if _, err := os.Stat(filepath.Join(r.runDir.Path, "tasks", "task-down", "response.md")); err != nil {
		t.Errorf("response.md not written: %v", err)
	}
}

func TestRetryWiringAuthenticationIsNotRetried(t *testing.T) {
	zeroRetryDelays(t)
	provider := &scriptedProvider{steps: []scriptedStep{{err: inference.ErrAuthentication}}}
	r := newRetryRunner(t, provider, Options{})

	_, err := r.executeTask(context.Background(), retryTask("task-auth"), 0)
	if err == nil {
		t.Fatal("executeTask() error = nil, want infrastructure error")
	}
	if !errors.Is(err, inference.ErrAuthentication) {
		t.Fatalf("errors.Is(error, ErrAuthentication) = false for %v", err)
	}
	if provider.calls != 1 {
		t.Fatalf("provider calls = %d, want 1", provider.calls)
	}
	if r.retries != 0 {
		t.Errorf("r.retries = %d, want 0", r.retries)
	}
}

func TestRetryWiringContextLengthIsModelFailure(t *testing.T) {
	zeroRetryDelays(t)
	provider := &scriptedProvider{steps: []scriptedStep{{err: inference.ErrContextLength}}}
	r := newRetryRunner(t, provider, Options{})

	run, err := r.executeTask(context.Background(), retryTask("task-context"), 0)
	if err != nil {
		t.Fatalf("executeTask() error = %v", err)
	}
	if provider.calls != 1 {
		t.Fatalf("provider calls = %d, want 1", provider.calls)
	}
	if run.score.Failure != scoring.FailureContextOverflow {
		t.Errorf("Failure = %q, want %q", run.score.Failure, scoring.FailureContextOverflow)
	}
	if run.timing.Retries != 0 {
		t.Errorf("Retries = %d, want 0", run.timing.Retries)
	}
}

func TestRetryWiringRequestTimeoutIsModelFailure(t *testing.T) {
	zeroRetryDelays(t)
	provider := &scriptedProvider{steps: []scriptedStep{{err: context.DeadlineExceeded}}}
	r := newRetryRunner(t, provider, Options{})

	run, err := r.executeTask(context.Background(), retryTask("task-timeout"), 0)
	if err != nil {
		t.Fatalf("executeTask() error = %v", err)
	}
	if provider.calls != 1 {
		t.Fatalf("provider calls = %d, want 1", provider.calls)
	}
	if run.score.Failure != scoring.FailureTimeout {
		t.Errorf("Failure = %q, want %q", run.score.Failure, scoring.FailureTimeout)
	}
	if run.timing.Retries != 0 {
		t.Errorf("Retries = %d, want 0", run.timing.Retries)
	}
}

func TestRetryWiringTaskTimingRetriesIsPerTask(t *testing.T) {
	zeroRetryDelays(t)
	success := scriptedStep{response: inference.Response{Text: retrySubmission, InputTokens: 10, OutputTokens: 20, FinishReason: "stop"}}
	provider := &scriptedProvider{steps: []scriptedStep{
		{err: inference.ErrRateLimited},
		success,
		success,
	}}
	r := newRetryRunner(t, provider, Options{})

	first, err := r.executeTask(context.Background(), retryTask("task-first"), 0)
	if err != nil {
		t.Fatalf("first executeTask() error = %v", err)
	}
	second, err := r.executeTask(context.Background(), retryTask("task-second"), 1)
	if err != nil {
		t.Fatalf("second executeTask() error = %v", err)
	}
	if first.timing.Retries != 1 {
		t.Errorf("first Retries = %d, want 1", first.timing.Retries)
	}
	if second.timing.Retries != 0 {
		t.Errorf("second Retries = %d, want 0", second.timing.Retries)
	}
	if r.retries != 1 {
		t.Errorf("r.retries = %d, want 1", r.retries)
	}
}

func TestRetryWiringStreamUnexpectedEOFWithFinishReasonSucceeds(t *testing.T) {
	zeroRetryDelays(t)
	provider := &scriptedProvider{steps: []scriptedStep{{
		events:    []inference.StreamEvent{{Text: retrySubmission, InputTokens: 5, OutputTokens: 10, FinishReason: "stop"}},
		streamErr: io.ErrUnexpectedEOF,
	}}}
	r := newRetryRunner(t, provider, Options{Streaming: true})

	run, err := r.executeTask(context.Background(), retryTask("task-stream-complete"), 0)
	if err != nil {
		t.Fatalf("executeTask() error = %v", err)
	}
	if provider.calls != 1 {
		t.Fatalf("provider calls = %d, want 1", provider.calls)
	}
	if run.timing.Retries != 0 {
		t.Errorf("Retries = %d, want 0", run.timing.Retries)
	}
	if len(run.timing.Requests) != 1 || !run.timing.Requests[0].Success {
		t.Errorf("Requests = %+v, want one successful request", run.timing.Requests)
	}
}

func TestRetryWiringStreamUnexpectedEOFWithoutFinishReasonRetries(t *testing.T) {
	zeroRetryDelays(t)
	provider := &scriptedProvider{steps: []scriptedStep{
		{
			events:    []inference.StreamEvent{{Text: "partial"}},
			streamErr: io.ErrUnexpectedEOF,
		},
		{
			events: []inference.StreamEvent{{Text: retrySubmission, InputTokens: 5, OutputTokens: 10, FinishReason: "stop", Done: true}},
		},
	}}
	r := newRetryRunner(t, provider, Options{Streaming: true})

	run, err := r.executeTask(context.Background(), retryTask("task-stream-retry"), 0)
	if err != nil {
		t.Fatalf("executeTask() error = %v", err)
	}
	if provider.calls != 2 {
		t.Fatalf("provider calls = %d, want 2", provider.calls)
	}
	if run.timing.Retries != 1 {
		t.Errorf("Retries = %d, want 1", run.timing.Retries)
	}
	if len(run.timing.Requests) != 2 {
		t.Fatalf("len(Requests) = %d, want 2", len(run.timing.Requests))
	}
	if run.timing.Requests[0].Success {
		t.Error("Requests[0].Success = true, want false")
	}
	if !run.timing.Requests[1].Success {
		t.Error("Requests[1].Success = false, want true")
	}
}
