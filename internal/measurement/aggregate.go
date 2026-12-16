package measurement

import "time"

// Snapshot is the aggregate of a set of request measurements.
type Snapshot struct {
	Tokens      TokenTotals
	Timing      Timing
	Throughput  Throughput
	Reliability Reliability
}

// Aggregate computes totals and distributions from request records. Values are
// derived from total tokens and total seconds, not from averaging per-request
// rates.
func Aggregate(requests []RequestMetrics, benchmarkWall time.Duration, taskWalls map[string]float64) Snapshot {
	snapshot := Snapshot{
		Timing: Timing{
			TaskWallS: taskWalls,
		},
		Reliability: Reliability{
			FinishReasons: make(map[string]int),
		},
		Throughput: Throughput{
			Method: "client_wall_clock",
		},
	}
	if snapshot.Timing.TaskWallS == nil {
		snapshot.Timing.TaskWallS = make(map[string]float64)
	}

	var (
		ttftValues        []float64
		interTokenValues  []float64
		requestWallValues []float64
		promptRates       []float64
		generationRates   []float64
		endToEndRates     []float64
		prefillSeconds    float64
		decodeSeconds     float64
		sawServerTokens   bool
		sawEstimated      bool
	)

	for index, request := range requests {
		if index == 0 {
			snapshot.Timing.ColdStartRequestWall = request.RequestWallMS
		}
		requestWallValues = append(requestWallValues, request.RequestWallMS)
		if request.TTFTMS != nil {
			ttftValues = append(ttftValues, *request.TTFTMS)
		}
		if request.PrefillMS != nil {
			prefillSeconds += *request.PrefillMS / 1000
		}
		if request.DecodeMS != nil {
			decodeSeconds += *request.DecodeMS / 1000
		}
		interTokenValues = append(interTokenValues, request.InterTokenLatencyMS...)

		snapshot.Tokens.PromptTokens += request.PromptTokens
		snapshot.Tokens.CompletionTokens += request.CompletionTokens
		snapshot.Tokens.ReasoningTokens += request.ReasoningTokens
		snapshot.Tokens.CachedPromptTokens += request.CachedPromptTokens
		snapshot.Tokens.TotalTokens += request.TotalTokens
		snapshot.Reliability.Requests++
		snapshot.Reliability.Retries += request.Retries

		switch request.TokenSource {
		case TokenSourceServer:
			sawServerTokens = true
		case TokenSourceEstimate:
			sawEstimated = true
		}

		if request.TimedOut {
			snapshot.Reliability.Timeouts++
		}
		if request.Success {
			snapshot.Reliability.Successes++
		} else {
			snapshot.Reliability.Failures++
		}
		reason := request.FinishReason
		if reason == "" {
			reason = "none"
		}
		snapshot.Reliability.FinishReasons[reason]++

		if request.RequestWallMS > 0 {
			endToEndRates = append(
				endToEndRates,
				float64(request.TotalTokens)/(request.RequestWallMS/1000),
			)
		}
		if request.PrefillMS != nil && *request.PrefillMS > 0 {
			promptRates = append(promptRates, float64(request.PromptTokens)/(*request.PrefillMS/1000))
		}
		if request.DecodeMS != nil && *request.DecodeMS > 0 {
			generationRates = append(
				generationRates,
				float64(request.CompletionTokens)/(*request.DecodeMS/1000),
			)
		}
	}

	snapshot.Timing.PromptReadingS = prefillSeconds
	snapshot.Timing.GenerationS = decodeSeconds
	snapshot.Timing.TTFTMS = Summarize(ttftValues)
	snapshot.Timing.InterTokenLatencyMS = Summarize(interTokenValues)
	snapshot.Timing.RequestWallMS = Summarize(requestWallValues)

	switch {
	case sawServerTokens && sawEstimated:
		snapshot.Tokens.Method = "mixed_server_usage_and_estimate"
		snapshot.Tokens.Estimated = true
	case sawEstimated:
		snapshot.Tokens.Method = "estimate"
		snapshot.Tokens.Estimated = true
	case sawServerTokens:
		snapshot.Tokens.Method = "server_usage"
	default:
		snapshot.Tokens.Method = "unavailable"
	}
	if snapshot.Tokens.TotalTokens == 0 {
		snapshot.Tokens.TotalTokens = snapshot.Tokens.PromptTokens + snapshot.Tokens.CompletionTokens
	}

	if prefillSeconds > 0 {
		snapshot.Throughput.PromptTokensPerS = float64(snapshot.Tokens.PromptTokens) / prefillSeconds
	}
	if decodeSeconds > 0 {
		snapshot.Throughput.GenerationTokensPerS = float64(snapshot.Tokens.CompletionTokens) / decodeSeconds
	}
	if benchmarkWall > 0 {
		snapshot.Throughput.EndToEndTokensPerS = float64(snapshot.Tokens.TotalTokens) / benchmarkWall.Seconds()
		snapshot.Throughput.RequestsPerS = float64(snapshot.Reliability.Successes) / benchmarkWall.Seconds()
	}

	snapshot.Throughput.PerRequestPromptTokensPerS = Summarize(promptRates)
	snapshot.Throughput.PerRequestGenerationTokensPerS = Summarize(generationRates)
	snapshot.Throughput.PerRequestEndToEndTokensPerS = Summarize(endToEndRates)

	return snapshot
}

// EstimateTokens estimates token usage for a text when a provider does not
// report usage. The method is deliberately simple: one token per four UTF-8
// bytes, rounded up. The result is always labelled as an estimate.
func EstimateTokens(text string) int {
	if text == "" {
		return 0
	}
	return (len(text) + 3) / 4
}
