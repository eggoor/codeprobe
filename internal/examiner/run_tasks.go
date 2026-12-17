package examiner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/eggoor/codeprobe/internal/execution"
	"github.com/eggoor/codeprobe/internal/inference"
	"github.com/eggoor/codeprobe/internal/measurement"
	"github.com/eggoor/codeprobe/internal/metadata"
	"github.com/eggoor/codeprobe/internal/results"
	"github.com/eggoor/codeprobe/internal/scoring"
	"github.com/eggoor/codeprobe/internal/task"
)

var refusalPattern = regexp.MustCompile(`(?i)\b(i (?:can't|cannot|won't|will not|am unable)|sorry,? but|as an ai)\b`)

// requestRetryDelays overrides the retry backoff schedule in tests. A nil
// slice selects defaultRetryDelays.
var requestRetryDelays []time.Duration

// attemptRecord holds everything measured for one generation and evaluation
// attempt.
type attemptRecord struct {
	attempt        int
	response       string
	responseBytes  int
	metrics        measurement.RequestMetrics
	failedRequests []measurement.RequestMetrics
	extractionErr  error
	files          []execution.SourceFile
	sourceStats    SourceStats
	outcome        scoring.AttemptOutcome
	buildResult    execution.Result
	runResults     []execution.Result
	checks         []scoring.CheckOutcome
	notes          []string
}

// requests returns the failed tries followed by the final request of this
// attempt. retryRequest includes the final request in failed when a wait is
// cancelled, so avoid listing it twice.
func (record attemptRecord) requests() []measurement.RequestMetrics {
	requests := make([]measurement.RequestMetrics, 0, len(record.failedRequests)+1)
	requests = append(requests, record.failedRequests...)
	if len(record.failedRequests) == 0 ||
		record.failedRequests[len(record.failedRequests)-1].RequestIndex != record.metrics.RequestIndex {
		requests = append(requests, record.metrics)
	}
	return requests
}

func (r *runner) executeTask(ctx context.Context, spec task.Task, index int) (taskRun, error) {
	taskStarted := time.Now()
	startedUTC := taskStarted.UTC().Format(time.RFC3339Nano)

	taskDir, err := r.runDir.TaskDir(spec.ID)
	if err != nil {
		return taskRun{}, err
	}
	prompt := BuildPrompt(spec.Prompt, r.opts.TargetFramework)
	if err := r.runDir.WriteText(path.Join("tasks", spec.ID, "prompt.md"), prompt); err != nil {
		return taskRun{}, err
	}

	attempts := r.opts.Attempts
	if attempts < 1 {
		attempts = 1
	}
	retriesBefore := r.retries
	records := make([]attemptRecord, 0, attempts)
	for attempt := 1; attempt <= attempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return taskRun{}, err
		}
		workspace := filepath.Join(taskDir, "code")
		if attempt > 1 {
			workspace = filepath.Join(taskDir, "attempts", fmt.Sprintf("%d", attempt), "code")
		}
		if err := os.MkdirAll(workspace, 0o755); err != nil {
			return taskRun{}, fmt.Errorf("create submission workspace: %w", err)
		}
		record, err := r.attemptTask(ctx, spec, prompt, workspace, attempt)
		if err != nil {
			var infra *infrastructureError
			if errors.As(err, &infra) {
				records = append(records, record)
				for _, rec := range records {
					r.requests = append(r.requests, rec.requests()...)
				}
				r.record.Reliability = measurement.Aggregate(r.requests, 0, nil).Reliability
				r.record.Reliability.Retries += r.retries
				if r.backend != nil {
					_ = r.saveAttemptArtifacts(spec, record)
				}
			}
			return taskRun{}, err
		}
		r.scoringWall += record.outcome.BuildDuration + time.Duration(runSeconds(record.runResults)*float64(time.Second))
		records = append(records, record)
		if err := r.saveAttemptArtifacts(spec, record); err != nil {
			return taskRun{}, err
		}
	}

	primary := records[0]
	taskOutcomes := make([]scoring.AttemptOutcome, 0, len(records))
	for _, record := range records {
		taskOutcomes = append(taskOutcomes, record.outcome)
	}
	primaryScore := scoring.ScoreTask(scoring.TaskOutcome{Task: spec, Attempts: taskOutcomes})
	passAtK := primaryScore.Passed
	for _, record := range records[1:] {
		single := scoring.ScoreTask(scoring.TaskOutcome{
			Task:     spec,
			Attempts: []scoring.AttemptOutcome{record.outcome},
		})
		if single.Passed {
			passAtK = true
		}
	}

	taskEnded := time.Now()
	timing := results.TaskTiming{
		TaskID:         spec.ID,
		StartedAtUTC:   startedUTC,
		EndedAtUTC:     taskEnded.UTC().Format(time.RFC3339Nano),
		TaskWallS:      round3(taskEnded.Sub(taskStarted).Seconds()),
		BuildS:         round3(primary.outcome.BuildDuration.Seconds()),
		CompileSuccess: primary.outcome.BuildSucceeded,
		RuntimeSuccess: runtimeSucceeded(spec, primary),
		SourceFiles:    primary.outcome.SourceFiles,
		SourceLines:    primary.outcome.SourceLines,
		SourceBytes:    primary.outcome.SourceBytes,
		BuildWarnings:  primary.outcome.BuildWarnings,
		BuildErrors:    primary.outcome.BuildErrors,
		TokenSource:    measurement.TokenSourceUnavailable,
		Retries:        r.retries - retriesBefore,
	}
	for index, record := range records {
		requests := record.requests()
		timing.Requests = append(timing.Requests, requests...)
		for _, request := range requests {
			timing.RequestWallMS = append(timing.RequestWallMS, request.RequestWallMS)
		}
		timing.PromptTokens += record.metrics.PromptTokens
		timing.CompletionTokens += record.metrics.CompletionTokens
		timing.ReasoningTokens += record.metrics.ReasoningTokens
		timing.CachedPromptTokens += record.metrics.CachedPromptTokens
		timing.TotalTokens += record.metrics.TotalTokens
		if index == 0 {
			// Top-level task metrics describe the authoritative primary
			// attempt; secondary attempts are reported separately below.
			timing.StdoutBytes = record.buildResult.StdoutBytes
			timing.StderrBytes = record.buildResult.StderrBytes
			for _, run := range record.runResults {
				timing.StdoutBytes += run.StdoutBytes
				timing.StderrBytes += run.StderrBytes
				timing.RunS += round3(run.Duration.Seconds())
			}
		}
		timing.PeakMemoryBytes = maxPointer(timing.PeakMemoryBytes, record.buildResult.PeakMemoryBytes)
		for _, run := range record.runResults {
			timing.PeakMemoryBytes = maxPointer(timing.PeakMemoryBytes, run.PeakMemoryBytes)
		}
		if record.metrics.TokenSource != "" && record.metrics.TokenSource != measurement.TokenSourceUnavailable {
			timing.TokenSource = record.metrics.TokenSource
		}
	}
	if timing.TokenSource == "" {
		timing.TokenSource = measurement.TokenSourceUnavailable
	}
	if len(primary.runResults) > 0 {
		exitCode := primary.runResults[0].ExitCode
		timing.ExitCode = &exitCode
	}
	if timing.PeakMemoryBytes != nil {
		timing.PeakMemoryMethod = "process_max_rss"
	}
	for index, record := range records {
		score := scoring.ScoreTask(scoring.TaskOutcome{
			Task:     spec,
			Attempts: []scoring.AttemptOutcome{record.outcome},
		})
		timing.Attempts = append(timing.Attempts, results.AttemptTiming{
			Attempt:        index + 1,
			TaskWallS:      round3(record.outcome.Duration.Seconds()),
			Requests:       record.requests(),
			BuildS:         round3(record.outcome.BuildDuration.Seconds()),
			RunS:           round3(runSeconds(record.runResults)),
			CompileSuccess: record.outcome.BuildSucceeded,
			RuntimeSuccess: runtimeSucceeded(spec, record),
			Passed:         score.Passed,
			Score:          score.Score,
		})
	}

	if err := r.runDir.WriteTaskJSON(spec.ID, "timing.json", timing); err != nil {
		return taskRun{}, err
	}
	if err := r.runDir.WriteTaskJSON(spec.ID, "score.json", primaryScore); err != nil {
		return taskRun{}, err
	}
	if err := r.runDir.WriteText(path.Join("tasks", spec.ID, "notes.md"), r.renderTaskNotes(spec, records, primaryScore)); err != nil {
		return taskRun{}, err
	}

	r.requests = append(r.requests, timing.Requests...)
	return taskRun{
		task:    spec,
		timing:  timing,
		score:   primaryScore,
		passAtK: passAtK,
	}, nil
}

func (r *runner) attemptTask(ctx context.Context, spec task.Task, prompt, workspace string, attempt int) (attemptRecord, error) {
	started := time.Now()
	record := attemptRecord{attempt: attempt}

	response, metrics, failed, err := retryRequest(ctx, requestRetryDelays, func(requestIndex int) (string, measurement.RequestMetrics, error) {
		return r.sendRequest(ctx, spec.ID, attempt, requestIndex, prompt, r.opts.MaxTokens)
	})
	record.response = response
	record.responseBytes = len(response)
	record.metrics = metrics
	record.failedRequests = failed
	r.retries += metrics.RequestIndex
	if err != nil {
		if ctx.Err() != nil {
			return record, ctx.Err()
		}
		record.notes = append(record.notes, "inference request failed: "+err.Error())
		var infra *infrastructureError
		if errors.As(err, &infra) {
			return record, fmt.Errorf("task %s: %w", spec.ID, err)
		}
		record.outcome.Failure = responseFailure(response, metrics.FinishReason)
		switch {
		case errors.Is(err, inference.ErrContextLength):
			record.outcome.Failure = scoring.FailureContextOverflow
		case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
			record.outcome.Failure = scoring.FailureTimeout
		}
		record.outcome.Duration = time.Since(started)
		record.outcome.PolicyMessages = append(record.outcome.PolicyMessages, "no submission was received")
		return record, nil
	}
	if err := ctx.Err(); err != nil {
		return record, err
	}

	files, extractionErr := execution.WriteFiles(workspace, response, spec.SourcePolicy)
	if extractionErr != nil {
		record.extractionErr = extractionErr
		record.notes = append(record.notes, "submission rejected: "+extractionErr.Error())
		record.outcome.Failure = responseFailure(response, metrics.FinishReason)
		if execution.IsPolicyViolation(extractionErr) {
			record.outcome.PolicyViolated = true
			record.outcome.PolicyMessages = append(record.outcome.PolicyMessages, extractionErr.Error())
		}
		record.outcome.Duration = time.Since(started)
		return record, nil
	}
	record.files = files
	record.sourceStats = ComputeSourceStats(workspace, files)
	record.outcome.SourceFiles = record.sourceStats.Files
	record.outcome.SourceBytes = record.sourceStats.Bytes
	record.outcome.SourceLines = record.sourceStats.Lines
	record.outcome.FormattingIssues = record.sourceStats.FormattingIssues

	// Run builds and programs in a temporary execution tree. This keeps the
	// submitted code/ directory exactly as received.
	execRoot, err := os.MkdirTemp("", "codeprobe-exec-")
	if err != nil {
		return record, fmt.Errorf("create execution workspace: %w", err)
	}
	defer os.RemoveAll(execRoot)
	execWorkspace := filepath.Join(execRoot, "work")
	if err := copyDirectory(workspace, execWorkspace); err != nil {
		return record, fmt.Errorf("prepare execution workspace: %w", err)
	}

	buildTimeout := time.Duration(spec.TimeoutSeconds) * time.Second
	if buildTimeout <= 0 {
		buildTimeout = 5 * time.Minute
	}
	buildLimits := r.opts.Limits
	buildLimits.Timeout = buildTimeout
	buildResult, err := r.backend.Execute(ctx, execution.CommandSpec{
		Name:    "build",
		Command: spec.BuildCommand,
		Dir:     execWorkspace,
		Limits:  buildLimits,
	})
	if err != nil {
		return record, fmt.Errorf("build command failed to start: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return record, err
	}
	record.buildResult = buildResult
	buildOutput := buildResult.Stdout + "\n" + buildResult.Stderr
	record.outcome.BuildWarnings, record.outcome.BuildErrors = BuildDiagnostics(buildOutput)
	record.outcome.BuildDuration = buildResult.Duration
	record.outcome.BuildSucceeded = buildResult.ExitCode == 0 && !buildResult.TimedOut
	if buildResult.TimedOut {
		record.outcome.TimedOut = true
	}

	if record.outcome.BuildSucceeded {
		for _, runSpec := range spec.Runs {
			runLimits := r.opts.Limits
			runLimits.Timeout = time.Duration(runSpec.TimeoutSeconds) * time.Second
			if runSpec.TimeoutSeconds <= 0 {
				runLimits.Timeout = 30 * time.Second
			}
			result, err := r.backend.Execute(ctx, execution.CommandSpec{
				Name:    runSpec.Name,
				Command: runSpec.Command,
				Dir:     execWorkspace,
				Stdin:   runSpec.Stdin,
				Limits:  runLimits,
			})
			if err != nil {
				return record, fmt.Errorf("run %q failed to start: %w", runSpec.Name, err)
			}
			if err := ctx.Err(); err != nil {
				return record, err
			}
			record.runResults = append(record.runResults, result)
			runOutcome := scoring.RunOutcome{
				Name:        runSpec.Name,
				Command:     runSpec.Command,
				ExitCode:    result.ExitCode,
				Stdout:      result.Stdout,
				Stderr:      result.Stderr,
				StdoutBytes: result.StdoutBytes,
				StderrBytes: result.StderrBytes,
				Duration:    result.Duration,
				TimedOut:    result.TimedOut,
			}
			for _, check := range runSpec.Checks {
				outcome := EvaluateCheck(check, execWorkspace, result)
				outcome.Run = runSpec.Name
				record.checks = append(record.checks, outcome)
				runOutcome.Checks = append(runOutcome.Checks, outcome)
			}
			record.outcome.Runs = append(record.outcome.Runs, runOutcome)
			if result.TimedOut {
				record.outcome.TimedOut = true
			}
		}
	}

	record.outcome.Duration = time.Since(started)
	switch {
	case metrics.FinishReason == "length":
		record.outcome.Failure = scoring.FailureTruncation
	case metrics.FinishReason == "content_filter":
		record.outcome.Failure = scoring.FailureRefusal
	case refusalPattern.MatchString(response):
		record.outcome.Failure = scoring.FailureRefusal
	case record.outcome.TimedOut:
		record.outcome.Failure = scoring.FailureTimeout
	case !record.outcome.BuildSucceeded:
		record.outcome.Failure = scoring.FailureBuildError
	default:
		record.outcome.Failure = scoring.FailureNone
	}
	record.outcome.BuildLog = buildLogText(buildResult)
	return record, nil
}

func (r *runner) sendRequest(
	ctx context.Context,
	taskID string,
	attempt int,
	requestIndex int,
	prompt string,
	maxTokens int,
) (string, measurement.RequestMetrics, error) {
	started := time.Now()
	metrics := measurement.RequestMetrics{
		TaskID:       taskID,
		Attempt:      attempt,
		RequestIndex: requestIndex,
		StartedAtUTC: started.UTC().Format(time.RFC3339Nano),
		Streaming:    r.opts.Streaming,
		TokenSource:  measurement.TokenSourceUnavailable,
	}
	request := inference.Request{
		Model:       r.selectedModel.ModelID,
		System:      r.opts.SystemPrompt,
		Prompt:      prompt,
		MaxTokens:   maxTokens,
		Temperature: r.opts.Temperature,
		TopP:        r.opts.TopP,
		TopK:        r.opts.TopK,
		Seed:        r.opts.Seed,
		Stop:        r.opts.Stop,
	}

	requestCtx, cancel := context.WithTimeout(ctx, r.opts.RequestTimeout)
	defer cancel()

	finish := func(text string, promptTokens, completionTokens, reasoningTokens, cachedTokens int, finishReason string, ttft, decode time.Duration, interToken []time.Duration, requestErr error) (string, measurement.RequestMetrics, error) {
		metrics.RequestWallMS = round3(measurement.Milliseconds(time.Since(started)))
		metrics.PromptTokens = promptTokens
		metrics.CompletionTokens = completionTokens
		metrics.ReasoningTokens = reasoningTokens
		metrics.CachedPromptTokens = cachedTokens
		metrics.TokenSource = measurement.TokenSourceServer
		if requestErr != nil && promptTokens == 0 && completionTokens == 0 && reasoningTokens == 0 && cachedTokens == 0 {
			metrics.TokenSource = measurement.TokenSourceUnavailable
		} else {
			if promptTokens <= 0 {
				metrics.PromptTokens = measurement.EstimateTokens(prompt)
				metrics.TokenSource = measurement.TokenSourceEstimate
			}
			if completionTokens <= 0 && text != "" {
				metrics.CompletionTokens = measurement.EstimateTokens(text)
				metrics.TokenSource = measurement.TokenSourceEstimate
			}
			if metrics.PromptTokens == 0 && metrics.CompletionTokens == 0 {
				metrics.TokenSource = measurement.TokenSourceUnavailable
			}
		}
		metrics.TotalTokens = metrics.PromptTokens + metrics.CompletionTokens
		metrics.FinishReason = finishReason
		if ttft > 0 {
			value := round3(measurement.Milliseconds(ttft))
			metrics.TTFTMS = &value
			metrics.PrefillMS = &value
			metrics.PrefillEstimated = true
		}
		if decode > 0 {
			value := round3(measurement.Milliseconds(decode))
			metrics.DecodeMS = &value
		}
		for _, gap := range interToken {
			metrics.InterTokenLatencyMS = append(metrics.InterTokenLatencyMS, round3(measurement.Milliseconds(gap)))
		}
		if requestErr != nil {
			metrics.Success = false
			metrics.Error = requestErr.Error()
			metrics.TimedOut = errors.Is(requestErr, context.DeadlineExceeded) ||
				errors.Is(requestCtx.Err(), context.DeadlineExceeded)
			return text, metrics, requestErr
		}
		metrics.Success = true
		return text, metrics, nil
	}

	if r.opts.Streaming {
		stream, err := r.provider.Stream(requestCtx, request)
		if err != nil {
			return finish("", 0, 0, 0, 0, "", 0, 0, nil, err)
		}
		collected, streamErr := measurement.CollectStream(stream, started)
		if errors.Is(streamErr, io.ErrUnexpectedEOF) && collected.FinishReason != "" {
			streamErr = nil
		}
		return finish(
			collected.Text,
			collected.InputTokens,
			collected.OutputTokens,
			collected.ReasoningTokens,
			collected.CachedPromptTokens,
			collected.FinishReason,
			collected.TTFT,
			collected.Decode,
			collected.InterTokenLatency,
			streamErr,
		)
	}

	response, err := r.provider.Generate(requestCtx, request)
	if err != nil {
		return finish("", 0, 0, 0, 0, "", 0, 0, nil, err)
	}
	return finish(
		response.Text,
		response.InputTokens,
		response.OutputTokens,
		response.ReasoningTokens,
		response.CachedPromptTokens,
		response.FinishReason,
		0,
		0,
		nil,
		nil,
	)
}

func (r *runner) performWarmup(ctx context.Context) error {
	started := time.Now()
	text, metrics, _, err := retryRequest(ctx, requestRetryDelays, func(requestIndex int) (string, measurement.RequestMetrics, error) {
		return r.sendRequest(ctx, "", 0, requestIndex,
			"Reply with the single word: ready", 16)
	})
	r.retries += metrics.RequestIndex
	warmup := &results.Warmup{
		Performed:     true,
		StartedAtUTC:  started.UTC().Format(time.RFC3339Nano),
		Metrics:       &metrics,
		ResponseBytes: len(text),
	}
	if err != nil {
		warmup.Error = err.Error()
	}
	r.warmup = warmup
	return err
}

func (r *runner) saveAttemptArtifacts(spec task.Task, record attemptRecord) error {
	base := path.Join("tasks", spec.ID)
	if record.attempt > 1 {
		base = path.Join(base, "attempts", fmt.Sprintf("%d", record.attempt))
	}
	if err := r.runDir.WriteText(path.Join(base, "response.md"), record.response); err != nil {
		return err
	}
	if err := r.runDir.WriteText(path.Join(base, "build.log"), buildLogText(record.buildResult)); err != nil {
		return err
	}
	if err := r.runDir.WriteText(path.Join(base, "test.log"), FormatTestLog(record.runResults, record.checks, r.backend.Name())); err != nil {
		return err
	}
	return nil
}

func buildLogText(result execution.Result) string {
	var builder strings.Builder
	builder.WriteString("# command: " + result.Command + "\n")
	builder.WriteString(fmt.Sprintf("# exit_code: %d\n", result.ExitCode))
	builder.WriteString(fmt.Sprintf("# duration_ms: %.3f\n", result.DurationMS))
	if result.TimedOut {
		builder.WriteString("# timed_out: true\n")
	}
	if result.Error != "" {
		builder.WriteString("# error: " + result.Error + "\n")
	}
	builder.WriteString("\n[stdout]\n")
	builder.WriteString(result.Stdout)
	if result.Stdout != "" && !strings.HasSuffix(result.Stdout, "\n") {
		builder.WriteByte('\n')
	}
	builder.WriteString("\n[stderr]\n")
	builder.WriteString(result.Stderr)
	if result.Stderr != "" && !strings.HasSuffix(result.Stderr, "\n") {
		builder.WriteByte('\n')
	}
	return builder.String()
}

func (r *runner) renderTaskNotes(spec task.Task, records []attemptRecord, score scoring.TaskScore) string {
	var builder strings.Builder
	builder.WriteString("# " + spec.ID + ": " + spec.Title + "\n\n")
	builder.WriteString(fmt.Sprintf("- difficulty: `%s` (weight %d)\n", spec.Difficulty, spec.Difficulty.Weight()))
	builder.WriteString(fmt.Sprintf("- model: `%s`\n", r.opts.ModelName))
	builder.WriteString(fmt.Sprintf("- target framework: `%s`\n", r.opts.TargetFramework))
	builder.WriteString(fmt.Sprintf("- execution backend: `%s`\n", r.backend.Name()))
	builder.WriteString(fmt.Sprintf("- prompt SHA-256: `%s`\n", hashString(BuildPrompt(spec.Prompt, r.opts.TargetFramework))))
	builder.WriteString(fmt.Sprintf("- passed: `%t`\n", score.Passed))
	builder.WriteString(fmt.Sprintf("- score: `%.2f` (acceptance %.2f, contract %.2f, quality %.2f, efficiency %.2f)\n",
		score.Score, score.Components.Acceptance, score.Components.Contract,
		score.Components.Quality, score.Components.Efficiency))
	builder.WriteString(fmt.Sprintf("- checks: %d/%d passed\n", score.PassedChecks, score.TotalChecks))
	builder.WriteString(fmt.Sprintf("- failure taxonomy: `%s`\n\n", score.Failure))

	for _, record := range records {
		builder.WriteString(fmt.Sprintf("## Attempt %d\n\n", record.attempt))
		builder.WriteString(fmt.Sprintf("- response bytes: %d\n", record.responseBytes))
		builder.WriteString(fmt.Sprintf("- request wall: %.3f ms\n", record.metrics.RequestWallMS))
		builder.WriteString(fmt.Sprintf("- prompt tokens: %d (%s)\n", record.metrics.PromptTokens, record.metrics.TokenSource))
		builder.WriteString(fmt.Sprintf("- completion tokens: %d\n", record.metrics.CompletionTokens))
		builder.WriteString(fmt.Sprintf("- finish reason: `%s`\n", record.metrics.FinishReason))
		builder.WriteString(fmt.Sprintf("- build exit code: %d (warnings %d, errors %d)\n",
			record.buildResult.ExitCode, record.outcome.BuildWarnings, record.outcome.BuildErrors))
		builder.WriteString(fmt.Sprintf("- source files: %d, lines: %d, bytes: %d\n",
			record.outcome.SourceFiles, record.outcome.SourceLines, record.outcome.SourceBytes))
		if record.extractionErr != nil {
			builder.WriteString("- submission error: " + record.extractionErr.Error() + "\n")
		}
		for _, note := range record.notes {
			builder.WriteString("- note: " + note + "\n")
		}
		for _, failed := range record.failedRequests {
			builder.WriteString(fmt.Sprintf("- retried request `%d`: %s\n",
				failed.RequestIndex, singleLine(metadata.RedactString(failed.Error))))
		}
		for _, check := range record.checks {
			status := "PASS"
			if !check.Passed {
				status = "FAIL"
			}
			builder.WriteString(fmt.Sprintf("- %s `%s` (`%s`)\n", status, check.Name, check.Type))
			if !check.Passed {
				if check.Expected != "" {
					builder.WriteString("  - expected: " + singleLine(check.Expected) + "\n")
				}
				if check.Actual != "" {
					builder.WriteString("  - actual: " + singleLine(check.Actual) + "\n")
				}
			}
		}
		builder.WriteString("\n")
	}

	builder.WriteString("## Artifacts\n\n")
	builder.WriteString("- `prompt.md`, `response.md`, `code/`, `build.log`, `test.log`, `timing.json`, `score.json`\n")
	builder.WriteString("- secondary attempts are stored under `attempts/<n>/` when configured\n")
	return builder.String()
}

func responseFailure(response, finishReason string) string {
	switch {
	case finishReason == "length":
		return scoring.FailureTruncation
	case finishReason == "content_filter":
		return scoring.FailureRefusal
	case refusalPattern.MatchString(response):
		return scoring.FailureRefusal
	default:
		return scoring.FailureInvalidResponse
	}
}

func runtimeSucceeded(spec task.Task, record attemptRecord) bool {
	if !record.outcome.BuildSucceeded || record.outcome.TimedOut {
		return false
	}
	if len(record.runResults) != len(spec.Runs) {
		return false
	}
	for _, run := range record.runResults {
		if run.TimedOut {
			return false
		}
	}
	for _, check := range record.checks {
		if check.Type == task.CheckExitCode && !check.Passed {
			return false
		}
	}
	return true
}

func runSeconds(results []execution.Result) float64 {
	var total float64
	for _, result := range results {
		total += result.Duration.Seconds()
	}
	return total
}

func maxPointer(current, candidate *int64) *int64 {
	if candidate == nil {
		return current
	}
	if current == nil || *candidate > *current {
		value := *candidate
		return &value
	}
	return current
}
