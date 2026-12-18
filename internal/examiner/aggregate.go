package examiner

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/eggoor/codeprobe/internal/measurement"
	"github.com/eggoor/codeprobe/internal/metadata"
	"github.com/eggoor/codeprobe/internal/results"
	"github.com/eggoor/codeprobe/internal/scoring"
)

// finalize computes aggregate measurements and scores, writes examiner stats,
// run.json and summary.md.
func (r *runner) finalize(ctx context.Context) error {
	now := time.Now()
	wall := r.benchmarkEnd.Sub(r.benchmarkStart)
	if wall < 0 {
		wall = 0
	}

	taskWalls := make(map[string]float64, len(r.taskRuns))
	for _, run := range r.taskRuns {
		taskWalls[run.task.ID] = run.timing.TaskWallS
	}
	snapshot := measurement.Aggregate(r.requests, wall, taskWalls)
	r.record.Tokens = snapshot.Tokens
	r.record.Timing = snapshot.Timing
	r.record.Throughput = snapshot.Throughput
	r.record.Throughput.Method = throughputMethod(r.requests)
	r.record.Reliability = snapshot.Reliability
	r.record.Reliability.Retries += r.retries
	r.record.Warmup = r.warmup

	var scores []scoring.TaskScore
	passAtK := make(map[string]bool, len(r.taskRuns))
	for _, run := range r.taskRuns {
		scores = append(scores, run.score)
		passAtK[run.task.ID] = run.passAtK
	}
	aggregate := scoring.AggregateScores(scores, r.tasks, passAtK)

	quality := r.computeRunQuality()
	finalScores := scoring.FinalizeScores(
		aggregate,
		r.metadataScore.Total,
		quality.Score,
		wall,
		scores,
	)
	finalScores.RunQualityDetail = quality.ByArea
	r.record.Scores = &finalScores
	r.record.Derived = r.derive(aggregate, snapshot, wall)
	if r.opts.Attempts > 1 {
		variance := r.attemptScoreVariance()
		r.record.Derived.ScoreVariance = variance
	}

	r.record.BenchmarkWallS = round3(wall.Seconds())
	r.record.ScoringWallS = round3(r.scoringWall.Seconds())
	r.record.EndedAtUTC = now.UTC().Format(time.RFC3339Nano)
	r.record.TotalWallS = round3(now.Sub(r.started).Seconds())

	requestCount := len(r.requests)
	failures := r.record.Reliability.Failures
	retries := r.record.Reliability.Retries
	metadata.FinishExaminerStats(&r.stats, now, requestCount)
	r.stats.Errors = &failures
	r.stats.Retries = &retries
	if err := r.runDir.WriteText("summary.md", r.renderSummary(quality)); err != nil {
		return err
	}
	filesWritten := countFiles(r.runDir.Path)
	r.stats.FilesWritten = &filesWritten
	if err := r.runDir.WriteJSON("examiner/stats.json", r.stats); err != nil {
		return err
	}
	return nil
}

func throughputMethod(requests []measurement.RequestMetrics) string {
	withTiming := 0
	withServer := 0
	for _, request := range requests {
		if !request.Success {
			continue
		}
		if request.PrefillMS == nil && request.DecodeMS == nil {
			continue
		}
		withTiming++
		if request.ServerTimings {
			withServer++
		}
	}
	switch {
	case withTiming == 0:
		return "unavailable"
	case withServer == withTiming:
		return "server"
	case withServer == 0:
		return "client_estimate"
	default:
		return "mixed"
	}
}

func (r *runner) derive(aggregate scoring.Aggregate, snapshot measurement.Snapshot, wall time.Duration) results.Derived {
	derived := results.Derived{
		TasksAttempted:       aggregate.TasksAttempted,
		TasksPassed:          aggregate.TasksPassed,
		PassRate:             aggregate.PassRate,
		PassAt1:              aggregate.PassAt1,
		PassAtK:              aggregate.PassAtK,
		PassRateByDifficulty: map[string]float64{},
		AverageTaskScore:     aggregate.AverageTaskScore,
		MedianTaskScore:      aggregate.MedianTaskScore,
		ScoreStdDev:          aggregate.ScoreStdDev,
		FailureTaxonomy:      aggregate.FailureTaxonomy,
	}
	for difficulty, bucket := range aggregate.ByDifficulty {
		if bucket.Tasks > 0 {
			derived.PassRateByDifficulty[difficulty] = round4(float64(bucket.Passed) / float64(bucket.Tasks))
		}
	}

	compiled := 0
	runtime := 0
	for _, run := range r.taskRuns {
		if run.timing.CompileSuccess {
			compiled++
		}
		if run.timing.RuntimeSuccess {
			runtime++
		}
	}
	if len(r.taskRuns) > 0 {
		derived.CompileSuccessRate = round4(float64(compiled) / float64(len(r.taskRuns)))
		derived.RuntimeSuccessRate = round4(float64(runtime) / float64(len(r.taskRuns)))
	}
	if aggregate.TasksPassed > 0 {
		tokens := float64(snapshot.Tokens.TotalTokens) / float64(aggregate.TasksPassed)
		seconds := wall.Seconds() / float64(aggregate.TasksPassed)
		derived.TokensPerPassedTask = &tokens
		derived.WallTimePerPassedTask = &seconds
	}
	if snapshot.Tokens.TotalTokens > 0 {
		reasoningRatio := float64(snapshot.Tokens.ReasoningTokens) / float64(snapshot.Tokens.TotalTokens)
		derived.ReasoningTokenRatio = &reasoningRatio
		completionRatio := float64(snapshot.Tokens.CompletionTokens) / float64(snapshot.Tokens.TotalTokens)
		derived.CompletionTokenRatio = &completionRatio
	}
	if snapshot.Tokens.PromptTokens > 0 {
		cacheHitRate := float64(snapshot.Tokens.CachedPromptTokens) / float64(snapshot.Tokens.PromptTokens)
		derived.CacheHitRate = &cacheHitRate
	}
	return derived
}

func (r *runner) attemptScoreVariance() *float64 {
	var values []float64
	for _, run := range r.taskRuns {
		for _, attempt := range run.timing.Attempts {
			values = append(values, attempt.Score)
		}
	}
	if len(values) < 2 {
		return nil
	}
	var sum float64
	for _, value := range values {
		sum += value
	}
	mean := sum / float64(len(values))
	var variance float64
	for _, value := range values {
		delta := value - mean
		variance += delta * delta
	}
	variance /= float64(len(values))
	return &variance
}

func (r *runner) computeRunQuality() scoring.QualityReport {
	var items []scoring.QualityItem
	add := func(area, name string, points float64, status scoring.QualityStatus, reason, evidence string) {
		item := scoring.QualityItem{
			Area:     area,
			Name:     name,
			Points:   points,
			Status:   status,
			Reason:   reason,
			Evidence: evidence,
		}
		items = append(items, item)
	}

	// Timing and token completeness: 30 points.
	tokenStatus := scoring.QualityMissing
	tokenReason := "no token accounting was recorded"
	if r.record.Tokens.Method != "" && r.record.Tokens.Method != "unavailable" &&
		r.record.Tokens.TotalTokens > 0 {
		tokenStatus = scoring.QualityPresent
		tokenReason = ""
	}
	add("timing", "prompt and completion token accounting", 8, tokenStatus, tokenReason, "run.json.tokens")

	ttftStatus := scoring.QualityMissing
	ttftReason := "time to first token was not measured"
	if r.record.Timing.TTFTMS.Count > 0 {
		ttftStatus = scoring.QualityPresent
		ttftReason = ""
	} else if !r.opts.Streaming {
		ttftStatus = scoring.QualityUnavailable
		ttftReason = "streaming was disabled for this run, so TTFT cannot be measured"
	}
	add("timing", "time to first token distribution", 6, ttftStatus, ttftReason, "run.json.timing.ttft_ms")

	prefillStatus := scoring.QualityMissing
	prefillReason := "prompt reading and generation time were not recorded"
	if r.record.Timing.PromptReadingS > 0 && r.record.Timing.GenerationS > 0 {
		prefillStatus = scoring.QualityPresent
		prefillReason = ""
	}
	add("timing", "prompt reading and generation time", 6, prefillStatus, prefillReason, "run.json.timing")

	taskStatus := scoring.QualityPresent
	taskReason := ""
	if len(r.record.Timing.TaskWallS) != len(r.tasks) || len(r.tasks) == 0 {
		taskStatus = scoring.QualityMissing
		taskReason = "not every task recorded a wall time"
	}
	add("timing", "per-task wall times", 5, taskStatus, taskReason, "tasks/<id>/timing.json")

	finishStatus := scoring.QualityPresent
	finishReason := ""
	known := 0
	for name, count := range r.record.Reliability.FinishReasons {
		if name != "none" && count > 0 {
			known += count
		}
	}
	if known == 0 {
		finishStatus = scoring.QualityMissing
		finishReason = "the server did not report a known finish reason"
	}
	add("timing", "finish reasons", 5, finishStatus, finishReason, "run.json.reliability.finish_reasons")

	// Environment control: 20 points.
	quietStatus := scoring.QualityUnavailable
	quietReason := "quiet state was not recorded"
	if r.testeeEnvironment.Conditions.Quiet != nil {
		quietReason = ""
		if *r.testeeEnvironment.Conditions.Quiet {
			quietStatus = scoring.QualityPresent
		} else {
			quietStatus = scoring.QualityMissing
			quietReason = "the host was not quiet during the benchmark"
		}
	}
	add("environment_control", "quiet machine", 8, quietStatus, quietReason, "testee/environment.json.conditions.quiet")

	powerStatus := scoring.QualityUnavailable
	powerReason := "power source or thermal state was not exposed"
	if r.testeeEnvironment.Load.PowerSource != nil || r.testeeEnvironment.Load.ThermalState != nil {
		powerStatus = scoring.QualityPresent
		powerReason = ""
	}
	add("environment_control", "power and thermal state", 6, powerStatus, powerReason, "testee/environment.json.load")

	throttleStatus := scoring.QualityUnavailable
	throttleReason := "thermal throttling state was not exposed"
	if r.testeeEnvironment.Load.Throttled != nil {
		throttleReason = ""
		if *r.testeeEnvironment.Load.Throttled {
			throttleStatus = scoring.QualityMissing
			throttleReason = "the host reported thermal throttling"
		} else {
			throttleStatus = scoring.QualityPresent
		}
	}
	add("environment_control", "no thermal throttling", 6, throttleStatus, throttleReason, "testee/environment.json.load.throttled")

	// Reproducibility: 20 points.
	samplingStatus := scoring.QualityMissing
	samplingReason := "sampling settings were not fixed"
	if r.opts.Temperature != nil && r.opts.TopP != nil && r.opts.MaxTokens > 0 {
		samplingStatus = scoring.QualityPresent
		samplingReason = ""
	}
	add("reproducibility", "fixed sampling settings", 6, samplingStatus, samplingReason, "run.json.settings")

	seedStatus := scoring.QualityMissing
	seedReason := "no seed was configured"
	if r.opts.Seed != nil {
		seedStatus = scoring.QualityPresent
		seedReason = ""
	} else {
		seedStatus = scoring.QualityUnavailable
		seedReason = "the inference server does not guarantee seeded sampling"
	}
	add("reproducibility", "seed recorded", 4, seedStatus, seedReason, "run.json.settings.seed")

	versionStatus := scoring.QualityUnavailable
	versionReason := "toolchain or server versions were not exposed"
	if r.record.Settings.Stack != nil && r.record.Settings.Stack.Toolchain != "" &&
		r.testeeEnvironment.OS.Kernel != nil &&
		r.serverMetadata.Software.Version != nil {
		versionStatus = scoring.QualityPresent
		versionReason = ""
	}
	add("reproducibility", "toolchain and server versions", 5, versionStatus, versionReason, "run.json.settings.stack.toolchain, testee/environment.json, testee/server.json")

	hashStatus := scoring.QualityMissing
	hashReason := "model files were not hashed"
	if r.modelMetadata.Files.ManifestSHA256 != nil && r.modelMetadata.Files.TotalBlobBytes > 0 {
		hashStatus = scoring.QualityPresent
		hashReason = ""
	}
	add("reproducibility", "model file hashes", 5, hashStatus, hashReason, "testee/model.json.files")

	// Reliability: 15 points.
	attemptStatus := scoring.QualityPresent
	attemptReason := ""
	if len(r.taskRuns) != len(r.tasks) || len(r.tasks) == 0 {
		attemptStatus = scoring.QualityMissing
		attemptReason = "not every selected task was attempted"
	}
	add("reliability", "all selected tasks attempted", 8, attemptStatus, attemptReason, "run.json.derived.tasks_attempted")

	errorStatus := scoring.QualityPresent
	errorReason := ""
	if r.infraError != nil {
		errorStatus = scoring.QualityMissing
		errorReason = "an infrastructure error interrupted the run"
	}
	add("reliability", "retries and errors documented", 7, errorStatus, errorReason, "run.json.reliability")

	// Artifact completeness: 15 points.
	artifactStatus := scoring.QualityPresent
	artifactReason := ""
	required := []string{"prompt.md", "response.md", "build.log", "test.log", "timing.json", "score.json", "notes.md"}
	for _, run := range r.taskRuns {
		for _, name := range append([]string{"code"}, required...) {
			target := filepath.Join(r.runDir.Path, "tasks", run.task.ID, name)
			info, err := os.Stat(target)
			if err != nil || (name == "code" && !info.IsDir()) || (name != "code" && !info.Mode().IsRegular()) {
				artifactStatus = scoring.QualityMissing
				artifactReason = "missing tasks/" + run.task.ID + "/" + name
				break
			}
		}
		if artifactStatus == scoring.QualityMissing {
			break
		}
	}
	add("artifacts", "prompt, response, code, build and test logs", 5, artifactStatus, artifactReason, "tasks/<id>/")

	rawStatus := scoring.QualityMissing
	rawReason := "no raw evidence was saved"
	if countFiles(filepath.Join(r.runDir.Path, "raw")) > 0 {
		rawStatus = scoring.QualityPresent
		rawReason = ""
	}
	add("artifacts", "raw command and server evidence", 4, rawStatus, rawReason, "raw/")

	examinerStatus := scoring.QualityPresent
	examinerReason := ""
	for _, name := range []string{"environment.json", "model.json", "server.json", "stats.json"} {
		if _, err := os.Stat(filepath.Join(r.runDir.Path, "examiner", name)); err != nil {
			examinerStatus = scoring.QualityMissing
			examinerReason = "missing examiner/" + name
			break
		}
	}
	add("artifacts", "examiner self-information", 6, examinerStatus, examinerReason, "examiner/")

	return scoring.RunQuality(items)
}

func countFiles(directory string) int {
	count := 0
	_ = filepath.WalkDir(directory, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !entry.IsDir() {
			count++
		}
		return nil
	})
	return count
}

func round4(value float64) float64 {
	return math.Round(value*10000) / 10000
}
