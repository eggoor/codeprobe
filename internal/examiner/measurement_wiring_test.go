package examiner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/eggoor/codeprobe/internal/execution"
	"github.com/eggoor/codeprobe/internal/hostmetrics"
	"github.com/eggoor/codeprobe/internal/inference"
	"github.com/eggoor/codeprobe/internal/measurement"
	"github.com/eggoor/codeprobe/internal/metadata"
	"github.com/eggoor/codeprobe/internal/results"
	"github.com/eggoor/codeprobe/internal/task"
)

func TestMain(m *testing.M) {
	newHostResourceSampler = func() resourceSampler {
		return &fakeSampler{summary: hostmetrics.Summary{Samples: 1}}
	}
	os.Exit(m.Run())
}

type timingProvider struct {
	resp inference.Response
	err  error
}

func (p timingProvider) Models(context.Context) ([]inference.ModelInfo, error) {
	return nil, nil
}
func (p timingProvider) Generate(context.Context, inference.Request) (inference.Response, error) {
	return p.resp, p.err
}
func (p timingProvider) Stream(context.Context, inference.Request) (inference.Stream, error) {
	return nil, errors.New("unexpected stream")
}

type streamTimingProvider struct {
	events []inference.StreamEvent
}

func (p streamTimingProvider) Models(context.Context) ([]inference.ModelInfo, error) {
	return nil, nil
}
func (p streamTimingProvider) Generate(context.Context, inference.Request) (inference.Response, error) {
	return inference.Response{}, errors.New("unexpected generate")
}
func (p streamTimingProvider) Stream(context.Context, inference.Request) (inference.Stream, error) {
	return &fakeStream{events: p.events}, nil
}

type fakeStream struct {
	events []inference.StreamEvent
	index  int
}

func (s *fakeStream) Recv() (inference.StreamEvent, error) {
	if s.index >= len(s.events) {
		return inference.StreamEvent{}, errors.New("stream exhausted")
	}
	event := s.events[s.index]
	s.index++
	return event, nil
}
func (s *fakeStream) Close() error { return nil }

type fakeSampler struct {
	started int
	stopped int
	summary hostmetrics.Summary
}

func (f *fakeSampler) Start(context.Context) { f.started++ }
func (f *fakeSampler) Stop() hostmetrics.Summary {
	f.stopped++
	return f.summary
}

func float64Ptr(v float64) *float64 { return &v }
func int64Ptr(v int64) *int64       { return &v }

func TestSendRequestUsesServerTimingsNonStreaming(t *testing.T) {
	r := testAttemptRunner(timingProvider{resp: inference.Response{
		Text:         "ok",
		InputTokens:  10,
		OutputTokens: 5,
		FinishReason: "stop",
		Timings: &inference.ServerTimings{
			PromptMS:    float64Ptr(12.5),
			PredictedMS: float64Ptr(34.0),
		},
	}}, &scriptedBackend{})

	text, metrics, err := r.sendRequest(context.Background(), "task", 1, 0, "prompt", 64)
	if err != nil {
		t.Fatalf("sendRequest() error = %v", err)
	}
	if text != "ok" {
		t.Fatalf("text = %q", text)
	}
	if metrics.TTFTMS != nil {
		t.Fatalf("TTFTMS = %v, want nil for non-streaming", *metrics.TTFTMS)
	}
	if metrics.PrefillMS == nil || *metrics.PrefillMS != 12.5 {
		t.Fatalf("PrefillMS = %v, want 12.5", metrics.PrefillMS)
	}
	if metrics.PrefillEstimated {
		t.Fatal("PrefillEstimated = true, want false")
	}
	if metrics.DecodeMS == nil || *metrics.DecodeMS != 34.0 {
		t.Fatalf("DecodeMS = %v, want 34.0", metrics.DecodeMS)
	}
}

func TestSendRequestUsesServerTimingsStreaming(t *testing.T) {
	r := testAttemptRunner(streamTimingProvider{events: []inference.StreamEvent{
		{Text: "he"},
		{Text: "llo", FinishReason: "stop", InputTokens: 3, OutputTokens: 2, Timings: &inference.ServerTimings{PromptMS: float64Ptr(7.0), PredictedMS: float64Ptr(9.0)}, Done: true},
	}}, &scriptedBackend{})
	r.opts.Streaming = true

	_, metrics, err := r.sendRequest(context.Background(), "task", 1, 0, "prompt", 64)
	if err != nil {
		t.Fatalf("sendRequest() error = %v", err)
	}
	if metrics.TTFTMS == nil {
		t.Fatal("TTFTMS = nil, want client-measured TTFT")
	}
	if metrics.PrefillMS == nil || *metrics.PrefillMS != 7.0 {
		t.Fatalf("PrefillMS = %v, want 7.0", metrics.PrefillMS)
	}
	if metrics.PrefillEstimated {
		t.Fatal("PrefillEstimated = true, want false when server prompt timing exists")
	}
	if metrics.DecodeMS == nil || *metrics.DecodeMS != 9.0 {
		t.Fatalf("DecodeMS = %v, want 9.0", metrics.DecodeMS)
	}
}

func TestThroughputMethod(t *testing.T) {
	server := measurement.RequestMetrics{Success: true, PrefillMS: float64Ptr(1), DecodeMS: float64Ptr(2), ServerTimings: true}
	client := measurement.RequestMetrics{Success: true, Streaming: true, PrefillMS: float64Ptr(1), PrefillEstimated: true}
	none := measurement.RequestMetrics{Success: false}

	if got := throughputMethod([]measurement.RequestMetrics{server, server}); got != "server" {
		t.Fatalf("all server = %q", got)
	}
	if got := throughputMethod([]measurement.RequestMetrics{client, client}); got != "client_estimate" {
		t.Fatalf("all client = %q", got)
	}
	if got := throughputMethod([]measurement.RequestMetrics{server, client}); got != "mixed" {
		t.Fatalf("mixed = %q", got)
	}
	if got := throughputMethod([]measurement.RequestMetrics{none}); got != "unavailable" {
		t.Fatalf("no successful = %q", got)
	}
	noTiming := measurement.RequestMetrics{Success: true}
	if got := throughputMethod([]measurement.RequestMetrics{noTiming, noTiming}); got != "unavailable" {
		t.Fatalf("no timings = %q", got)
	}
}

func TestRemoteEndpointResources(t *testing.T) {
	r := &runner{record: results.RunRecord{}}
	sampler := r.startResourceSampler(context.Background(), "https://example.com/v1")
	if sampler != nil {
		t.Fatal("expected nil sampler for remote endpoint")
	}
	want := "the inference server is remote; its resource use was not measured"
	for _, key := range []string{"peak_ram_bytes", "peak_vram_bytes", "avg_cpu_pct", "avg_gpu_pct", "peak_power_w", "energy_j", "peak_temp_c", "throttled"} {
		if r.record.Resources.Notes[key] != want {
			t.Fatalf("note[%s] = %q", key, r.record.Resources.Notes[key])
		}
	}
	if r.record.Resources.PeakRAMBytes != nil || r.record.Resources.AvgCPUPct != nil {
		t.Fatalf("expected nil values, got %+v", r.record.Resources)
	}
}

func TestLocalEndpointUsesFakeSampler(t *testing.T) {
	sampler := &fakeSampler{summary: hostmetrics.Summary{
		Samples:      2,
		PeakRAMBytes: int64Ptr(2048),
		AvgCPUPct:    float64Ptr(12.5),
		Notes:        map[string]string{"peak_vram_bytes": "nvidia-smi is not available"},
	}}
	r := &runner{record: results.RunRecord{}}
	r.newSampler = func() resourceSampler { return sampler }

	s := r.startResourceSampler(context.Background(), "http://127.0.0.1:8080/v1")
	if s == nil {
		t.Fatal("expected sampler")
	}
	if sampler.started != 1 {
		t.Fatalf("started = %d", sampler.started)
	}
	r.stopResourceSampler(s)
	if sampler.stopped != 1 {
		t.Fatalf("stopped = %d", sampler.stopped)
	}
	if r.record.Resources.PeakRAMBytes == nil || *r.record.Resources.PeakRAMBytes != 2048 {
		t.Fatalf("peak ram = %v", r.record.Resources.PeakRAMBytes)
	}
	if r.record.Resources.Notes["scope"] != "system-wide values, including builds and the examiner" {
		t.Fatalf("scope note = %q", r.record.Resources.Notes["scope"])
	}
}

func TestRunBenchmarkStopsSamplerOnInfraError(t *testing.T) {
	zeroRetryDelays(t)
	sampler := &fakeSampler{summary: hostmetrics.Summary{Samples: 3, PeakRAMBytes: int64Ptr(1024)}}
	unavailable := fmt.Errorf("server down: %w", inference.ErrUnavailable)
	provider := &scriptedProvider{steps: []scriptedStep{
		{err: unavailable}, {err: unavailable}, {err: unavailable}, {err: unavailable},
	}}
	r := newRetryRunner(t, provider, Options{})
	r.newSampler = func() resourceSampler { return sampler }
	r.tasks = []task.Task{retryTask("task-infra")}

	err := r.runBenchmark(context.Background(), "http://127.0.0.1:8080")
	if err == nil {
		t.Fatal("expected error")
	}
	if !errors.Is(err, inference.ErrUnavailable) {
		t.Fatalf("error = %v", err)
	}
	if sampler.started != 1 || sampler.stopped != 1 {
		t.Fatalf("started/stopped = %d/%d, want 1/1", sampler.started, sampler.stopped)
	}
	if r.record.Resources.PeakRAMBytes == nil || *r.record.Resources.PeakRAMBytes != 1024 {
		t.Fatalf("resources not stored: %+v", r.record.Resources)
	}
}

func TestRunBenchmarkStopsSamplerOnCancelledContext(t *testing.T) {
	zeroRetryDelays(t)
	sampler := &fakeSampler{summary: hostmetrics.Summary{Samples: 1, PeakRAMBytes: int64Ptr(99)}}
	r := newRetryRunner(t, &scriptedProvider{}, Options{})
	r.newSampler = func() resourceSampler { return sampler }
	r.tasks = []task.Task{retryTask("task-cancel")}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := r.runBenchmark(ctx, "http://127.0.0.1:8080")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if sampler.started != 1 || sampler.stopped != 1 {
		t.Fatalf("started/stopped = %d/%d, want 1/1", sampler.started, sampler.stopped)
	}
	if r.record.Resources.PeakRAMBytes == nil || *r.record.Resources.PeakRAMBytes != 99 {
		t.Fatalf("resources not stored: %+v", r.record.Resources)
	}
}

func TestRunBenchmarkStopsSamplerOnSuccess(t *testing.T) {
	zeroRetryDelays(t)
	sampler := &fakeSampler{summary: hostmetrics.Summary{Samples: 2, AvgCPUPct: float64Ptr(55.5)}}
	provider := &scriptedProvider{steps: []scriptedStep{
		{response: inference.Response{Text: retrySubmission, InputTokens: 1, OutputTokens: 1, FinishReason: "stop"}},
	}}
	r := newRetryRunner(t, provider, Options{})
	r.newSampler = func() resourceSampler { return sampler }
	r.tasks = []task.Task{retryTask("task-ok")}

	if err := r.runBenchmark(context.Background(), "http://127.0.0.1:8080"); err != nil {
		t.Fatalf("runBenchmark() error = %v", err)
	}
	if sampler.started != 1 || sampler.stopped != 1 {
		t.Fatalf("started/stopped = %d/%d, want 1/1", sampler.started, sampler.stopped)
	}
	if r.record.Resources.AvgCPUPct == nil || *r.record.Resources.AvgCPUPct != 55.5 {
		t.Fatalf("resources not stored: %+v", r.record.Resources)
	}
	if len(r.taskRuns) != 1 {
		t.Fatalf("taskRuns = %d, want 1", len(r.taskRuns))
	}
}

type startErrorBackend struct{}

func (startErrorBackend) Name() string                { return "test" }
func (startErrorBackend) Check(context.Context) error { return nil }
func (startErrorBackend) Details() map[string]string  { return map[string]string{} }
func (startErrorBackend) Execute(context.Context, execution.CommandSpec) (execution.Result, error) {
	return execution.Result{}, errors.New("boom")
}

func TestTaskErrorIncludesTaskIDOnce(t *testing.T) {
	err := ensureTaskID("task1", errors.New("build command failed to start: boom"))
	if strings.Count(err.Error(), "task1") != 1 {
		t.Fatalf("expected task id once, got %q", err.Error())
	}
	already := ensureTaskID("task1", errors.New("task task1: inference failed"))
	if strings.Count(already.Error(), "task1") != 1 {
		t.Fatalf("expected task id once, got %q", already.Error())
	}
}

func TestBuildStartFailureIncludesTaskID(t *testing.T) {
	r := testAttemptRunner(staticProvider{text: "```csharp file=Program.cs\nclass X{}\n```"}, startErrorBackend{})
	spec := task.Task{ID: "task-build-start", Prompt: "x"}
	_, err := r.attemptTask(context.Background(), spec, "prompt", t.TempDir(), 1)
	if err == nil {
		t.Fatal("expected error")
	}
	wrapped := ensureTaskID(spec.ID, err)
	if strings.Count(wrapped.Error(), spec.ID) != 1 {
		t.Fatalf("task id count = %d in %q", strings.Count(wrapped.Error(), spec.ID), wrapped.Error())
	}
	if !strings.Contains(wrapped.Error(), "build command failed to start") {
		t.Fatalf("error = %q", wrapped.Error())
	}
}

func TestInferenceFailureIncludesTaskID(t *testing.T) {
	zeroRetryDelays(t)
	r := testAttemptRunner(timingProvider{err: &infrastructureError{Err: errors.New("dial tcp: timeout")}}, &scriptedBackend{})
	spec := task.Task{ID: "task-infer", Prompt: "x"}
	_, err := r.attemptTask(context.Background(), spec, "prompt", t.TempDir(), 1)
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Count(err.Error(), spec.ID) != 1 {
		t.Fatalf("task id count = %d in %q", strings.Count(err.Error(), spec.ID), err.Error())
	}
}

func TestExaminerStatsNullTokensWithReason(t *testing.T) {
	start := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	stats := metadata.NewExaminerStats(metadata.ExaminerInput{Harness: "codex"}, start)
	ended := start.Add(10 * time.Second)
	metadata.FinishExaminerStats(&stats, ended, 7)

	if stats.TesteeRequests == nil || *stats.TesteeRequests != 7 {
		t.Fatalf("testee requests = %v", stats.TesteeRequests)
	}
	if stats.PromptTokens != nil || stats.CompletionTokens != nil || stats.ReasoningTokens != nil || stats.CachedPromptTokens != nil {
		t.Fatalf("expected token fields nil, got %+v", stats)
	}
	if stats.TTFTMS != nil || stats.PromptTokensPerS != nil || stats.GenerationTokensPerS != nil {
		t.Fatalf("expected timing/throughput nil, got %+v", stats)
	}
	found := false
	for _, note := range stats.Notes {
		if strings.Contains(note, "the harness does not expose the examining agent's usage") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("missing reason note: %v", stats.Notes)
	}
}

func TestSendRequestSetsServerTimingsField(t *testing.T) {
	r := testAttemptRunner(timingProvider{resp: inference.Response{
		Text: "ok", InputTokens: 1, OutputTokens: 1, FinishReason: "stop",
		Timings: &inference.ServerTimings{PromptMS: float64Ptr(1)},
	}}, &scriptedBackend{})
	_, metrics, err := r.sendRequest(context.Background(), "task", 1, 0, "p", 16)
	if err != nil {
		t.Fatal(err)
	}
	if !metrics.ServerTimings {
		t.Fatal("ServerTimings = false, want true")
	}

	r2 := testAttemptRunner(timingProvider{resp: inference.Response{
		Text: "ok", InputTokens: 1, OutputTokens: 1, FinishReason: "stop",
	}}, &scriptedBackend{})
	_, metrics2, err := r2.sendRequest(context.Background(), "task", 1, 0, "p", 16)
	if err != nil {
		t.Fatal(err)
	}
	if metrics2.ServerTimings {
		t.Fatal("ServerTimings = true, want false when no server timings")
	}
}
