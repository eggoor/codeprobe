package examiner

import (
	"fmt"
	"sort"
	"strings"

	"github.com/eggoor/codeprobe/internal/results"
	"github.com/eggoor/codeprobe/internal/scoring"
)

// RenderFailureSummary documents a run that stopped before a model score could
// be assigned.
func RenderFailureSummary(record *results.RunRecord, runErr error) string {
	var builder strings.Builder
	builder.WriteString("# CodeProbe run failed: " + record.ModelName + "\n\n")
	builder.WriteString("**Status:** `failed`\n\n")
	builder.WriteString(fmt.Sprintf("- Started: `%s`\n", record.StartedAtUTC))
	builder.WriteString(fmt.Sprintf("- Ended: `%s`\n", record.EndedAtUTC))
	builder.WriteString(fmt.Sprintf("- Total wall time: %.3f s\n", record.TotalWallS))
	builder.WriteString(fmt.Sprintf("- Metadata collection: %.3f s\n", record.MetadataCollectionS))
	builder.WriteString("\n## Failure\n\n")
	builder.WriteString("```\n" + runErr.Error() + "\n```\n\n")
	builder.WriteString("## Score\n\n")
	builder.WriteString("No model score is assigned for this run. ")
	builder.WriteString("Preflight metadata and any collected evidence remain in the run directory ")
	builder.WriteString("for diagnosis and comparison.\n\n")
	builder.WriteString("## Artifacts\n\n")
	builder.WriteString("- `testee/`, `examiner/` metadata collected before the failure\n")
	builder.WriteString("- `metadata-score.json` when metadata collection completed\n")
	builder.WriteString("- `raw/` command and server evidence\n")
	builder.WriteString("- `run.json` with the recorded error\n")
	return builder.String()
}

func (r *runner) renderSummary(quality scoring.QualityReport) string {
	record := &r.record
	var builder strings.Builder
	builder.WriteString("# CodeProbe run: " + record.ModelName + "\n\n")
	if record.Scores != nil && record.Scores.Provisional {
		builder.WriteString("> **Provisional result.** Metadata completeness or run quality is below 70; ")
		builder.WriteString("treat the score as provisional.\n\n")
	}

	builder.WriteString("## Result\n\n")
	builder.WriteString("| Metric | Value |\n|---|---:|\n")
	if record.Scores != nil {
		builder.WriteString(fmt.Sprintf("| Overall score | %.2f |\n", record.Scores.OverallScore))
		builder.WriteString(fmt.Sprintf("| Test score | %.2f |\n", record.Scores.TestScore))
		builder.WriteString(fmt.Sprintf("| Metadata completeness | %.2f |\n", record.Scores.MetadataCompleteness))
		builder.WriteString(fmt.Sprintf("| Run quality | %.2f |\n", record.Scores.RunQuality))
		builder.WriteString(fmt.Sprintf("| Confidence | `%s` |\n", record.Scores.Confidence))
		builder.WriteString(fmt.Sprintf("| Provisional | `%t` |\n", record.Scores.Provisional))
		builder.WriteString(fmt.Sprintf("| pass@1 | %.4f (%d/%d) |\n",
			record.Scores.PassAt1, record.Scores.TasksPassedAt1, record.Scores.TasksTotal))
		if r.opts.Attempts > 1 {
			builder.WriteString(fmt.Sprintf("| pass@%d | %.4f (%d/%d) |\n",
				r.opts.Attempts, record.Scores.PassAtK, record.Scores.TasksPassedAtK, record.Scores.TasksTotal))
		}
	}
	builder.WriteString(fmt.Sprintf("| Benchmark wall time | %.3f s |\n", record.BenchmarkWallS))
	builder.WriteString(fmt.Sprintf("| Total wall time | %.3f s |\n", record.TotalWallS))
	builder.WriteString("\n")

	builder.WriteString("## Configuration\n\n")
	builder.WriteString(fmt.Sprintf("- Model directory: `%s`\n", record.ModelDir))
	builder.WriteString(fmt.Sprintf("- API model ID: `%s`\n", record.Settings.ModelID))
	builder.WriteString(fmt.Sprintf("- Endpoint: `%s`\n", record.Settings.BaseURL))
	if record.Settings.Stack != nil {
		builder.WriteString(fmt.Sprintf("- Stack: `%s` %s %s, toolchain %s\n",
			record.Settings.Stack.ID,
			record.Settings.Stack.DisplayName,
			record.Settings.Stack.Version,
			record.Settings.Stack.Toolchain))
	}
	if record.Settings.TargetFramework != "" {
		builder.WriteString(fmt.Sprintf("- Target framework: `%s`\n", record.Settings.TargetFramework))
	}
	builder.WriteString(fmt.Sprintf("- Execution backend: `%s`\n", record.Settings.Backend))
	for _, key := range sortedKeys(record.Settings.BackendDetails) {
		builder.WriteString(fmt.Sprintf("  - %s: %s\n", key, record.Settings.BackendDetails[key]))
	}
	builder.WriteString(fmt.Sprintf("- Attempts: %d\n", record.Settings.Attempts))
	builder.WriteString(fmt.Sprintf("- Streaming: `%t`\n", record.Settings.Streaming))
	builder.WriteString(fmt.Sprintf("- Max tokens: %d\n", record.Settings.MaxTokens))
	if record.Settings.Temperature != nil {
		builder.WriteString(fmt.Sprintf("- Temperature: %.3f\n", *record.Settings.Temperature))
	}
	if record.Settings.TopP != nil {
		builder.WriteString(fmt.Sprintf("- top_p: %.3f\n", *record.Settings.TopP))
	}
	if record.Settings.Seed != nil {
		builder.WriteString(fmt.Sprintf("- Seed: %d\n", *record.Settings.Seed))
	}
	builder.WriteString("\n")

	builder.WriteString("## Timing and throughput\n\n")
	builder.WriteString("| Metric | Value |\n|---|---:|\n")
	builder.WriteString(fmt.Sprintf("| Prompt tokens | %d |\n", record.Tokens.PromptTokens))
	builder.WriteString(fmt.Sprintf("| Completion tokens | %d |\n", record.Tokens.CompletionTokens))
	builder.WriteString(fmt.Sprintf("| Reasoning tokens | %d |\n", record.Tokens.ReasoningTokens))
	builder.WriteString(fmt.Sprintf("| Cached prompt tokens | %d |\n", record.Tokens.CachedPromptTokens))
	builder.WriteString(fmt.Sprintf("| Token source | `%s` |\n", record.Tokens.Method))
	builder.WriteString(fmt.Sprintf("| Prompt reading time | %.3f s |\n", record.Timing.PromptReadingS))
	builder.WriteString(fmt.Sprintf("| Generation time | %.3f s |\n", record.Timing.GenerationS))
	builder.WriteString(fmt.Sprintf("| Prompt tokens/s | %s |\n", formatRate(record.Throughput.PromptTokensPerS)))
	builder.WriteString(fmt.Sprintf("| Generation tokens/s | %s |\n", formatRate(record.Throughput.GenerationTokensPerS)))
	builder.WriteString(fmt.Sprintf("| End-to-end tokens/s | %.3f |\n", record.Throughput.EndToEndTokensPerS))
	if record.Throughput.Method != "" {
		builder.WriteString(fmt.Sprintf("| Throughput method | `%s` |\n", record.Throughput.Method))
	}
	if record.Timing.TTFTMS.Count > 0 {
		builder.WriteString(fmt.Sprintf("| TTFT mean / median / p95 | %.3f / %.3f / %.3f ms |\n",
			record.Timing.TTFTMS.Mean, record.Timing.TTFTMS.Median, record.Timing.TTFTMS.P95))
	}
	builder.WriteString(fmt.Sprintf("| Requests / successes / failures | %d / %d / %d |\n",
		record.Reliability.Requests, record.Reliability.Successes, record.Reliability.Failures))
	builder.WriteString("\n")
	builder.WriteString("Throughput is computed from aggregate tokens divided by aggregate seconds, not by averaging per-request rates. ")
	builder.WriteString("Token counts are server-reported unless `run.json.tokens.method` says otherwise.\n\n")

	builder.WriteString("## Tasks\n\n")
	builder.WriteString("| Task | Difficulty | Score | Passed | Checks | Build | Wall (s) | Failure |\n")
	builder.WriteString("|---|---|---:|---|---:|---|---:|---|\n")
	var totalChecks, passedChecks int
	for _, run := range r.taskRuns {
		totalChecks += run.score.TotalChecks
		passedChecks += run.score.PassedChecks
		builder.WriteString(fmt.Sprintf("| %s | %s | %.2f | %t | %d/%d | %t | %.3f | `%s` |\n",
			run.task.ID,
			run.task.Difficulty,
			run.score.Score,
			run.score.Passed,
			run.score.PassedChecks,
			run.score.TotalChecks,
			run.score.Components.Contract >= 4,
			run.timing.TaskWallS,
			run.score.Failure,
		))
	}
	builder.WriteString(fmt.Sprintf("\nAcceptance checks: %d/%d passed.\n\n", passedChecks, totalChecks))

	if record.Scores != nil && len(record.Scores.ByDifficulty) > 0 {
		builder.WriteString("### By difficulty\n\n")
		builder.WriteString("| Difficulty | Tasks | Passed | Average score |\n|---|---:|---:|---:|\n")
		for _, name := range sortedKeys(record.Scores.ByDifficulty) {
			bucket := record.Scores.ByDifficulty[name]
			builder.WriteString(fmt.Sprintf("| %s | %d | %d | %.2f |\n",
				name, bucket.Tasks, bucket.Passed, bucket.AverageScore))
		}
		builder.WriteString("\n")
	}

	builder.WriteString("## Run quality detail\n\n")
	builder.WriteString(fmt.Sprintf("Run quality score: **%.2f**.\n\n", quality.Score))
	builder.WriteString("| Area | Earned | Maximum |\n|---|---:|---:|\n")
	for _, area := range sortedKeys(quality.ByAreaMax) {
		builder.WriteString(fmt.Sprintf("| %s | %.2f | %.2f |\n",
			area, quality.ByArea[area], quality.ByAreaMax[area]))
	}
	builder.WriteString("\n| Item | Status | Reason |\n|---|---|---|\n")
	for _, item := range quality.Items {
		reason := item.Reason
		if reason == "" {
			reason = "-"
		}
		builder.WriteString(fmt.Sprintf("| %s | `%s` | %s |\n", item.Name, item.Status, escapeCell(reason)))
	}
	builder.WriteString("\n")

	builder.WriteString("## Metadata completeness\n\n")
	builder.WriteString(fmt.Sprintf("Metadata completeness score: **%.2f / 100** (environment %.2f, model %.2f, server %.2f).\n\n",
		r.metadataScore.Total, r.metadataScore.Environment, r.metadataScore.Model, r.metadataScore.Server))
	missing := collectMissing(r)
	if len(missing) > 0 {
		builder.WriteString("| Field | Reason |\n|---|---|\n")
		for _, entry := range missing {
			builder.WriteString(fmt.Sprintf("| %s | %s |\n", entry[0], escapeCell(entry[1])))
		}
		builder.WriteString("\n")
	} else {
		builder.WriteString("No missing metadata was recorded.\n\n")
	}

	builder.WriteString("## Caveats\n\n")
	if record.Scores != nil && record.Scores.Provisional {
		builder.WriteString("- The result is provisional because metadata completeness or run quality is below 70.\n")
	}
	if r.opts.BackendName == "sandbox-exec" || record.Settings.Backend == "sandbox-exec" {
		builder.WriteString("- The macOS `sandbox-exec` backend runs commands directly on the host with broad process and Mach access, denies network and file writes outside the workspace, permits global file-metadata reads, applies per-process CPU-time and per-file size caps, and cannot enforce memory, CPU-core or PID limits. Prefer Docker for untrusted code.\n")
	}
	if record.Settings.Stack != nil && record.Settings.Stack.Toolchain != "" {
		builder.WriteString("- The toolchain version was recorded during preflight; see `run.json.settings.stack` and `raw/commands/toolchain-preflight.log`.\n")
	}
	builder.WriteString("- Generated code executed only through the configured backend; see `run.json.settings.backend_details` for its enforced guarantees.\n")
	builder.WriteString("- Infrastructure errors may be retried automatically; model-response failures are not retried.\n")
	if r.examinerServer.Shared.Shared != nil && *r.examinerServer.Shared.Shared {
		builder.WriteString("- The examiner and testee use the same configured inference endpoint; concurrent examiner and testee requests may interfere with timing measurements.\n")
	} else if r.examinerServer.API.BaseURL == nil {
		builder.WriteString("- The examiner inference server endpoint was not configured for the harness; `examiner/server.json` records null fields with reasons and its sharing with the testee server is unknown.\n")
	} else {
		builder.WriteString("- The examiner and testee inference endpoints differ in configuration, but distinct physical servers cannot be verified.\n")
	}
	if r.serverMetadata.Shared.Shared == nil {
		builder.WriteString("- Concurrent use of the inference server could not be observed; exclusive access is not guaranteed.\n")
	}
	builder.WriteString("\n")

	builder.WriteString("## Artifacts\n\n")
	builder.WriteString("- `run.json`, `metadata-score.json`, `summary.md`\n")
	builder.WriteString("- `testee/`, `examiner/` metadata\n")
	builder.WriteString("- `tasks/<id>/` prompts, responses, code, build/test logs, timing and scores\n")
	builder.WriteString("- `raw/` command, server and model evidence\n")
	return builder.String()
}

func collectMissing(r *runner) [][2]string {
	var entries [][2]string
	appendMissing := func(scope string, values map[string]string) {
		keys := make([]string, 0, len(values))
		for key := range values {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			entries = append(entries, [2]string{scope + "." + key, values[key]})
		}
	}
	appendMissing("environment", r.testeeEnvironment.Missing)
	appendMissing("model", r.modelMetadata.Missing)
	appendMissing("server", r.serverMetadata.Missing)
	return entries
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func escapeCell(value string) string {
	value = strings.ReplaceAll(value, "|", `\|`)
	value = strings.ReplaceAll(value, "\n", " ")
	return value
}

func formatRate(value float64) string {
	if value == 0 {
		return "not measured"
	}
	return fmt.Sprintf("%.3f", value)
}
