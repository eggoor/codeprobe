package measurement

import (
	"math"
	"testing"
	"time"

	"github.com/eggoor/codeprobe/internal/inference"
)

func almostEqual(left, right float64) bool {
	return math.Abs(left-right) < 1e-9
}

func TestSummarizeDistribution(t *testing.T) {
	distribution := Summarize([]float64{30, 10, 20, 40, math.NaN(), math.Inf(1)})
	if distribution.Count != 4 {
		t.Fatalf("Count = %d, want 4", distribution.Count)
	}
	if distribution.Min != 10 || distribution.Max != 40 {
		t.Errorf("Min/Max = %v/%v, want 10/40", distribution.Min, distribution.Max)
	}
	if distribution.Median != 20 {
		t.Errorf("Median = %v, want 20", distribution.Median)
	}
	if distribution.P95 != 40 {
		t.Errorf("P95 = %v, want 40", distribution.P95)
	}
	if !almostEqual(distribution.Mean, 25) {
		t.Errorf("Mean = %v, want 25", distribution.Mean)
	}
	if !almostEqual(distribution.StdDev, math.Sqrt(125)) {
		t.Errorf("StdDev = %v, want sqrt(125)", distribution.StdDev)
	}
}

func TestSummarizeEmpty(t *testing.T) {
	if distribution := Summarize(nil); distribution != (Distribution{}) {
		t.Fatalf("Summarize(nil) = %+v, want zero distribution", distribution)
	}
}

func TestAggregateUsesTotalsNotAverageRates(t *testing.T) {
	ttftA, ttftB := 100.0, 300.0
	decodeA, decodeB := 1000.0, 3000.0
	requests := []RequestMetrics{
		{
			PromptTokens: 100, CompletionTokens: 200, TotalTokens: 300,
			RequestWallMS: 2000, TTFTMS: &ttftA, PrefillMS: &ttftA, DecodeMS: &decodeA,
			TokenSource: TokenSourceServer, Success: true, FinishReason: "stop",
		},
		{
			PromptTokens: 300, CompletionTokens: 600, TotalTokens: 900,
			RequestWallMS: 4000, TTFTMS: &ttftB, PrefillMS: &ttftB, DecodeMS: &decodeB,
			TokenSource: TokenSourceEstimate, Success: false, FinishReason: "length",
		},
	}
	snapshot := Aggregate(requests, 10*time.Second, map[string]float64{"a": 1000})
	if snapshot.Tokens.PromptTokens != 400 || snapshot.Tokens.CompletionTokens != 800 {
		t.Fatalf("tokens = %+v", snapshot.Tokens)
	}
	if snapshot.Tokens.Method != "mixed_server_usage_and_estimate" {
		t.Errorf("token method = %q", snapshot.Tokens.Method)
	}
	wantPrompt := 400.0 / 0.4
	if !almostEqual(snapshot.Throughput.PromptTokensPerS, wantPrompt) {
		t.Errorf("prompt tokens/s = %v, want %v", snapshot.Throughput.PromptTokensPerS, wantPrompt)
	}
	wantGeneration := 800.0 / 4.0
	if !almostEqual(snapshot.Throughput.GenerationTokensPerS, wantGeneration) {
		t.Errorf("generation tokens/s = %v, want %v", snapshot.Throughput.GenerationTokensPerS, wantGeneration)
	}
	if !almostEqual(snapshot.Throughput.EndToEndTokensPerS, 120) {
		t.Errorf("end-to-end tokens/s = %v, want 120", snapshot.Throughput.EndToEndTokensPerS)
	}
	if snapshot.Reliability.Requests != 2 || snapshot.Reliability.Successes != 1 || snapshot.Reliability.Failures != 1 {
		t.Errorf("reliability = %+v", snapshot.Reliability)
	}
	if snapshot.Reliability.FinishReasons["stop"] != 1 || snapshot.Reliability.FinishReasons["length"] != 1 {
		t.Errorf("finish reasons = %+v", snapshot.Reliability.FinishReasons)
	}
	if snapshot.Timing.TaskWallS["a"] != 1000 {
		t.Errorf("task wall times = %+v", snapshot.Timing.TaskWallS)
	}
}

func TestEstimateTokensAndNormalizeOutput(t *testing.T) {
	if tokens := EstimateTokens("123456789"); tokens != 3 {
		t.Errorf("EstimateTokens = %d, want 3", tokens)
	}
	if tokens := EstimateTokens(""); tokens != 0 {
		t.Errorf("EstimateTokens(empty) = %d, want 0", tokens)
	}
	normalized := NormalizeOutput("hello\r\nworld  \r\n\r\n")
	if normalized != "hello\nworld" {
		t.Errorf("NormalizeOutput = %q", normalized)
	}
}

type testEventStream struct {
	events []inference.StreamEvent
	index  int
}

func (s *testEventStream) Recv() (inference.StreamEvent, error) {
	if s.index >= len(s.events) {
		return inference.StreamEvent{Done: true}, nil
	}
	event := s.events[s.index]
	s.index++
	return event, nil
}

func (s *testEventStream) Close() error {
	return nil
}

func TestCollectStreamKeepsLastServerTimings(t *testing.T) {
	firstPrompt, firstPredicted := 10.0, 20.0
	lastPrompt, lastPredicted, lastQueue := 30.0, 40.0, 5.0

	stream := &testEventStream{
		events: []inference.StreamEvent{
			{Text: "hello", Timings: &inference.ServerTimings{PromptMS: &firstPrompt, PredictedMS: &firstPredicted}},
			{Text: " world", Timings: &inference.ServerTimings{PromptMS: &lastPrompt, PredictedMS: &lastPredicted, QueueMS: &lastQueue}},
			{FinishReason: "stop"},
			{Done: true},
		},
	}

	result, err := CollectStream(stream, time.Now())
	if err != nil {
		t.Fatalf("CollectStream() error = %v", err)
	}
	if result.ServerTimings == nil {
		t.Fatal("ServerTimings = nil, want last reported timings")
	}
	if result.ServerTimings.PromptMS == nil || *result.ServerTimings.PromptMS != lastPrompt {
		t.Errorf("PromptMS = %v, want %v", result.ServerTimings.PromptMS, lastPrompt)
	}
	if result.ServerTimings.PredictedMS == nil || *result.ServerTimings.PredictedMS != lastPredicted {
		t.Errorf("PredictedMS = %v, want %v", result.ServerTimings.PredictedMS, lastPredicted)
	}
	if result.ServerTimings.QueueMS == nil || *result.ServerTimings.QueueMS != lastQueue {
		t.Errorf("QueueMS = %v, want %v", result.ServerTimings.QueueMS, lastQueue)
	}
}
