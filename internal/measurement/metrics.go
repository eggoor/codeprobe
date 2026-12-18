package measurement

import (
	"math"
	"sort"
	"time"
)

// Distribution summarizes a set of observations. An empty distribution has a
// zero Count and all values set to zero.
type Distribution struct {
	Count  int     `json:"count"`
	Mean   float64 `json:"mean"`
	Median float64 `json:"median"`
	P95    float64 `json:"p95"`
	Min    float64 `json:"min"`
	Max    float64 `json:"max"`
	StdDev float64 `json:"stddev"`
}

// Summarize computes population statistics for values. It never emits NaN or
// infinity.
func Summarize(values []float64) Distribution {
	clean := make([]float64, 0, len(values))
	for _, value := range values {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			continue
		}
		clean = append(clean, value)
	}
	if len(clean) == 0 {
		return Distribution{}
	}
	sort.Float64s(clean)

	distribution := Distribution{
		Count:  len(clean),
		Median: percentile(clean, 0.50),
		P95:    percentile(clean, 0.95),
		Min:    clean[0],
		Max:    clean[len(clean)-1],
	}

	var sum float64
	for _, value := range clean {
		sum += value
	}
	distribution.Mean = sum / float64(len(clean))

	var variance float64
	for _, value := range clean {
		delta := value - distribution.Mean
		variance += delta * delta
	}
	distribution.StdDev = math.Sqrt(variance / float64(len(clean)))
	return distribution
}

func percentile(sorted []float64, fraction float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	if fraction <= 0 {
		return sorted[0]
	}
	if fraction >= 1 {
		return sorted[len(sorted)-1]
	}
	rank := int(math.Ceil(fraction * float64(len(sorted))))
	if rank < 1 {
		rank = 1
	}
	if rank > len(sorted) {
		rank = len(sorted)
	}
	return sorted[rank-1]
}

// Milliseconds converts a duration into floating-point milliseconds.
func Milliseconds(duration time.Duration) float64 {
	return float64(duration) / float64(time.Millisecond)
}

// TokenTotals contains aggregate token counts and the accounting method.
type TokenTotals struct {
	PromptTokens       int    `json:"prompt_tokens"`
	CompletionTokens   int    `json:"completion_tokens"`
	ReasoningTokens    int    `json:"reasoning_tokens"`
	CachedPromptTokens int    `json:"cached_prompt_tokens"`
	TotalTokens        int    `json:"total_tokens"`
	Method             string `json:"method"`
	Estimated          bool   `json:"estimated"`
}

// Timing contains aggregate latency and duration values.
type Timing struct {
	PromptReadingS       float64            `json:"prompt_reading_s"`
	GenerationS          float64            `json:"generation_s"`
	TTFTMS               Distribution       `json:"ttft_ms"`
	InterTokenLatencyMS  Distribution       `json:"inter_token_latency_ms"`
	RequestWallMS        Distribution       `json:"request_wall_ms"`
	TaskWallS            map[string]float64 `json:"task_wall_s"`
	ColdStartRequestWall float64            `json:"cold_start_request_wall_ms"`
}

// Throughput contains aggregate rates measured from totals, never averaged
// from per-request rates.
type Throughput struct {
	PromptTokensPerS               float64      `json:"prompt_tokens_per_s"`
	GenerationTokensPerS           float64      `json:"generation_tokens_per_s"`
	EndToEndTokensPerS             float64      `json:"end_to_end_tokens_per_s"`
	RequestsPerS                   float64      `json:"requests_per_s"`
	Method                         string       `json:"method"`
	PerRequestPromptTokensPerS     Distribution `json:"per_request_prompt_tokens_per_s"`
	PerRequestGenerationTokensPerS Distribution `json:"per_request_generation_tokens_per_s"`
	PerRequestEndToEndTokensPerS   Distribution `json:"per_request_end_to_end_tokens_per_s"`
}

// Reliability contains request outcome counts.
type Reliability struct {
	Requests      int            `json:"requests"`
	Successes     int            `json:"successes"`
	Failures      int            `json:"failures"`
	Timeouts      int            `json:"timeouts"`
	Retries       int            `json:"retries"`
	FinishReasons map[string]int `json:"finish_reasons"`
}

// RequestSource values describe where token counts came from.
const (
	TokenSourceServer      = "server_usage"
	TokenSourceEstimate    = "estimate"
	TokenSourceUnavailable = "unavailable"
)

// RequestMetrics is the per-request record written to timing.json.
type RequestMetrics struct {
	TaskID              string    `json:"task_id,omitempty"`
	Attempt             int       `json:"attempt,omitempty"`
	RequestIndex        int       `json:"request_index"`
	StartedAtUTC        string    `json:"started_at_utc"`
	RequestWallMS       float64   `json:"request_wall_ms"`
	TTFTMS              *float64  `json:"ttft_ms"`
	PrefillMS           *float64  `json:"prefill_ms"`
	PrefillEstimated    bool      `json:"prefill_estimated"`
	DecodeMS            *float64  `json:"decode_ms"`
	InterTokenLatencyMS []float64 `json:"inter_token_latency_ms"`
	PromptTokens        int       `json:"prompt_tokens"`
	CompletionTokens    int       `json:"completion_tokens"`
	ReasoningTokens     int       `json:"reasoning_tokens"`
	CachedPromptTokens  int       `json:"cached_prompt_tokens"`
	TotalTokens         int       `json:"total_tokens"`
	TokenSource         string    `json:"token_source"`
	Streaming           bool      `json:"streaming"`
	ServerTimings       bool      `json:"server_timings,omitempty"`
	FinishReason        string    `json:"finish_reason,omitempty"`
	Success             bool      `json:"success"`
	TimedOut            bool      `json:"timed_out"`
	Error               string    `json:"error,omitempty"`
	Retries             int       `json:"retries"`
}
