package scoring

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/eggoor/codeprobe/internal/task"
)

// Failure taxonomy values used in run.json.derived.failure_taxonomy.
const (
	FailureNone            = "none"
	FailureBuildError      = "build_error"
	FailureRuntimeError    = "runtime_error"
	FailureWrongOutput     = "wrong_output"
	FailureTimeout         = "timeout"
	FailureRefusal         = "refusal"
	FailureTruncation      = "truncation"
	FailureContextOverflow = "context_overflow"
	FailureInvalidResponse = "invalid_response"
	FailureOther           = "other"
)

// CheckOutcome is one evaluated deterministic check.
type CheckOutcome struct {
	Run      string         `json:"run"`
	Name     string         `json:"name"`
	Type     task.CheckType `json:"type"`
	Passed   bool           `json:"passed"`
	Expected string         `json:"expected,omitempty"`
	Actual   string         `json:"actual,omitempty"`
	Message  string         `json:"message,omitempty"`
}

// RunOutcome records one command executed against a submission.
type RunOutcome struct {
	Name        string         `json:"name"`
	Command     string         `json:"command"`
	ExitCode    int            `json:"exit_code"`
	Stdout      string         `json:"-"`
	Stderr      string         `json:"-"`
	StderrBytes int            `json:"stderr_bytes"`
	StdoutBytes int            `json:"stdout_bytes"`
	Duration    time.Duration  `json:"-"`
	TimedOut    bool           `json:"timed_out"`
	Checks      []CheckOutcome `json:"checks"`
}

// AttemptOutcome is one complete build-and-test attempt for a task.
type AttemptOutcome struct {
	BuildSucceeded   bool          `json:"build_succeeded"`
	BuildWarnings    int           `json:"build_warnings"`
	BuildErrors      int           `json:"build_errors"`
	BuildDuration    time.Duration `json:"-"`
	BuildLog         string        `json:"-"`
	Runs             []RunOutcome  `json:"runs"`
	TimedOut         bool          `json:"timed_out"`
	PolicyViolated   bool          `json:"policy_violated"`
	PolicyMessages   []string      `json:"policy_messages,omitempty"`
	SourceFiles      int           `json:"source_files"`
	SourceBytes      int64         `json:"source_bytes"`
	SourceLines      int           `json:"source_lines"`
	FormattingIssues int           `json:"formatting_issues"`
	Duration         time.Duration `json:"-"`
	Failure          string        `json:"failure"`
}

// TaskOutcome contains all attempts for a task. The first attempt is primary.
type TaskOutcome struct {
	Task     task.Task
	Attempts []AttemptOutcome
}

// Components are the four task score components.
type Components struct {
	Acceptance float64 `json:"acceptance"`
	Contract   float64 `json:"contract"`
	Quality    float64 `json:"quality"`
	Efficiency float64 `json:"efficiency"`
}

// ContractDetail records the build-and-contract sub-scores.
type ContractDetail struct {
	Build        float64 `json:"build"`
	ExitCodes    float64 `json:"exit_codes"`
	Output       float64 `json:"output"`
	SourcePolicy float64 `json:"source_policy"`
}

// EfficiencyDetail records the timing ratio used by the efficiency component.
type EfficiencyDetail struct {
	MeasuredS float64 `json:"measured_s"`
	LimitS    float64 `json:"limit_s"`
	Ratio     float64 `json:"ratio"`
}

// TaskScore is the deterministic result for one task and one attempt.
type TaskScore struct {
	TaskID           string             `json:"task_id"`
	Title            string             `json:"title"`
	Difficulty       task.Difficulty    `json:"difficulty"`
	Weight           int                `json:"weight"`
	Attempt          int                `json:"attempt"`
	Passed           bool               `json:"passed"`
	Score            float64            `json:"score"`
	Components       Components         `json:"components"`
	PassedChecks     int                `json:"passed_checks"`
	TotalChecks      int                `json:"total_checks"`
	ContractDetail   ContractDetail     `json:"contract_detail"`
	QualityDetail    map[string]float64 `json:"quality_detail"`
	EfficiencyDetail EfficiencyDetail   `json:"efficiency_detail"`
	Failure          string             `json:"failure"`
	DurationS        float64            `json:"duration_s"`
	BuildDurationS   float64            `json:"build_duration_s"`
	SourceFiles      int                `json:"source_files"`
	SourceBytes      int64              `json:"source_bytes"`
	SourceLines      int                `json:"source_lines"`
	FormattingIssues int                `json:"formatting_issues"`
	Attempts         int                `json:"attempts,omitempty"`
}

// ScoreTask scores the primary attempt. failure is used for the taxonomy when
// the attempt did not pass.
func ScoreTask(outcome TaskOutcome) TaskScore {
	result := TaskScore{
		TaskID:      outcome.Task.ID,
		Title:       outcome.Task.Title,
		Difficulty:  outcome.Task.Difficulty,
		Weight:      outcome.Task.Difficulty.Weight(),
		Attempt:     1,
		TotalChecks: outcome.Task.CheckCount(),
		Failure:     FailureNone,
	}
	result.Attempts = len(outcome.Attempts)
	if len(outcome.Attempts) == 0 {
		result.Failure = FailureInvalidResponse
		result.Score = 0
		return result
	}

	primary := outcome.Attempts[0]
	result.PassedChecks = countPassedChecks(primary)
	result.Failure = primary.Failure
	if result.Failure == "" {
		result.Failure = FailureNone
	}
	result.DurationS = seconds(primary.Duration)
	result.BuildDurationS = seconds(primary.BuildDuration)
	result.SourceFiles = primary.SourceFiles
	result.SourceBytes = primary.SourceBytes
	result.SourceLines = primary.SourceLines
	result.FormattingIssues = primary.FormattingIssues

	allChecksPassed := result.TotalChecks > 0 && result.PassedChecks == result.TotalChecks
	exitCodesCorrect := exitCodesCorrect(outcome.Task, primary)
	outputMatches := exactOutputMatched(outcome.Task, primary)
	noSubmission := primary.SourceFiles == 0 && !primary.BuildSucceeded

	if primary.BuildSucceeded {
		result.Components.Acceptance = 70 * float64(result.PassedChecks) / float64(maxInt(result.TotalChecks, 1))
	}

	if !noSubmission {
		if primary.BuildSucceeded {
			result.ContractDetail.Build = 4
		}
		if exitCodesCorrect {
			result.ContractDetail.ExitCodes = 2
		}
		if outputMatches {
			result.ContractDetail.Output = 2
		}
		if !primary.PolicyViolated {
			result.ContractDetail.SourcePolicy = 2
		}
		result.Components.Contract = result.ContractDetail.Build +
			result.ContractDetail.ExitCodes +
			result.ContractDetail.Output +
			result.ContractDetail.SourcePolicy
	}

	quality, qualityDetail := scoreQuality(primary)
	result.Components.Quality = quality
	result.QualityDetail = qualityDetail

	limit := float64(outcome.Task.TimeoutSeconds)
	primaryMeasured := measuredSeconds(primary)
	primaryExecuted := primary.BuildSucceeded &&
		!primary.TimedOut &&
		len(primary.Runs) == len(outcome.Task.Runs)
	var executedMeasurements []float64
	for _, attempt := range outcome.Attempts {
		if attempt.BuildSucceeded &&
			!attempt.TimedOut &&
			len(attempt.Runs) == len(outcome.Task.Runs) {
			executedMeasurements = append(executedMeasurements, measuredSeconds(attempt))
		}
	}
	measured := primaryMeasured
	if primaryExecuted && len(executedMeasurements) > 0 {
		sort.Float64s(executedMeasurements)
		middle := len(executedMeasurements) / 2
		if len(executedMeasurements)%2 == 0 {
			measured = (executedMeasurements[middle-1] + executedMeasurements[middle]) / 2
		} else {
			measured = executedMeasurements[middle]
		}
	}
	ratio := 0.0
	if limit > 0 {
		ratio = measured / limit
	}
	result.EfficiencyDetail = EfficiencyDetail{
		MeasuredS: round2(measured),
		LimitS:    round2(limit),
		Ratio:     round2(ratio),
	}
	switch {
	case !primaryExecuted || primary.TimedOut || (limit > 0 && (primaryMeasured > limit || ratio > 1)):
		result.Components.Efficiency = 0
	case limit <= 0:
		result.Components.Efficiency = 10
	case ratio <= 0.25:
		result.Components.Efficiency = 10
	case ratio <= 0.50:
		result.Components.Efficiency = 7
	case ratio <= 0.75:
		result.Components.Efficiency = 4
	case ratio <= 1.00:
		result.Components.Efficiency = 1
	}

	result.Passed = primary.BuildSucceeded &&
		!primary.TimedOut &&
		!primary.PolicyViolated &&
		allChecksPassed &&
		exitCodesCorrect

	exceededHardLimit := !noSubmission && limit > 0 && primaryMeasured > limit
	if exceededHardLimit {
		result.Passed = false
		result.Components.Contract = 0
		result.Components.Efficiency = 0
		result.Failure = FailureTimeout
	}

	result.Score = result.Components.Acceptance +
		result.Components.Contract +
		result.Components.Quality +
		result.Components.Efficiency
	result.Score = round2(clamp(result.Score, 0, 100))
	if !result.Passed && result.Score > 69 {
		result.Score = 69
	}
	if !result.Passed && result.Failure == FailureNone {
		result.Failure = classifyFailure(primary)
	}
	return result
}

func measuredSeconds(attempt AttemptOutcome) float64 {
	measured := attempt.BuildDuration.Seconds()
	for _, run := range attempt.Runs {
		measured += run.Duration.Seconds()
	}
	return measured
}

func countPassedChecks(attempt AttemptOutcome) int {
	passed := 0
	for _, run := range attempt.Runs {
		for _, check := range run.Checks {
			if check.Passed {
				passed++
			}
		}
	}
	return passed
}

func exitCodesCorrect(spec task.Task, attempt AttemptOutcome) bool {
	if !attempt.BuildSucceeded || attempt.TimedOut {
		return false
	}
	for index, runSpec := range spec.Runs {
		if index >= len(attempt.Runs) {
			return false
		}
		outcome := attempt.Runs[index]
		if outcome.TimedOut {
			return false
		}
		expected := 0
		for _, check := range runSpec.Checks {
			if check.Type == task.CheckExitCode && check.ExitCode != nil {
				expected = *check.ExitCode
				break
			}
		}
		if outcome.ExitCode != expected {
			return false
		}
	}
	return true
}

func exactOutputMatched(spec task.Task, attempt AttemptOutcome) bool {
	if len(attempt.Runs) != len(spec.Runs) {
		return false
	}
	hasExact := false
	for _, run := range attempt.Runs {
		for _, check := range run.Checks {
			if check.Type != task.CheckStdoutEquals &&
				check.Type != task.CheckStdoutExact &&
				check.Type != task.CheckStderrEquals {
				continue
			}
			hasExact = true
			if !check.Passed {
				return false
			}
		}
	}
	if hasExact {
		return true
	}
	// No exact-output check exists. Award the output component only when every
	// output check passed.
	for _, run := range attempt.Runs {
		for _, check := range run.Checks {
			switch check.Type {
			case task.CheckStdoutContains, task.CheckStdoutAbsent,
				task.CheckStdoutMatches, task.CheckStderrContains:
				if !check.Passed {
					return false
				}
			}
		}
	}
	return attempt.BuildSucceeded
}

func scoreQuality(attempt AttemptOutcome) (float64, map[string]float64) {
	if !attempt.BuildSucceeded {
		return 0, map[string]float64{
			"base":       0,
			"warnings":   0,
			"dead_code":  0,
			"formatting": 0,
			"edge_cases": 0,
		}
	}
	detail := map[string]float64{
		"base":       10,
		"warnings":   0,
		"dead_code":  0,
		"formatting": 0,
		"edge_cases": 0,
	}
	score := 10.0

	warningPenalty := math.Min(float64(attempt.BuildWarnings)*2, 6)
	detail["warnings"] = -warningPenalty
	score -= warningPenalty

	lowerLog := strings.ToLower(buildLogText(attempt))
	if strings.Contains(lowerLog, "cs0168") ||
		strings.Contains(lowerLog, "cs0219") ||
		strings.Contains(lowerLog, "cs8321") {
		detail["dead_code"] = -2
		score -= 2
	}

	if attempt.FormattingIssues > 0 {
		detail["formatting"] = -1
		score -= 1
	}

	edgeFailures := 0
	for _, run := range attempt.Runs {
		for _, check := range run.Checks {
			if !check.Passed {
				edgeFailures++
			}
		}
	}
	edgePenalty := math.Min(float64(edgeFailures)*2, 6)
	detail["edge_cases"] = -edgePenalty
	score -= edgePenalty

	if score < 0 {
		score = 0
	}
	return round2(score), detail
}

// buildLogText is populated by the examiner in Failure or policy messages when
// warnings need to be inspected. Warnings are counted directly; this fallback
// keeps the dead-code check deterministic when a caller supplies text.
func buildLogText(attempt AttemptOutcome) string {
	return attempt.BuildLog + "\n" + strings.Join(attempt.PolicyMessages, "\n")
}

func classifyFailure(attempt AttemptOutcome) string {
	if attempt.TimedOut {
		return FailureTimeout
	}
	if !attempt.BuildSucceeded {
		return FailureBuildError
	}
	for _, run := range attempt.Runs {
		for _, check := range run.Checks {
			if check.Passed {
				continue
			}
			switch check.Type {
			case task.CheckExitCode, task.CheckStderrContains:
				return FailureRuntimeError
			default:
				return FailureWrongOutput
			}
		}
	}
	return FailureOther
}

// Aggregate is the difficulty-weighted task aggregate.
type Aggregate struct {
	TotalTasks       int                            `json:"total_tasks"`
	TasksAttempted   int                            `json:"tasks_attempted"`
	TasksPassed      int                            `json:"tasks_passed"`
	PassRate         float64                        `json:"pass_rate"`
	PassAt1          float64                        `json:"pass_at_1"`
	PassAtK          float64                        `json:"pass_at_k"`
	TasksPassedAtK   int                            `json:"tasks_passed_at_k"`
	TestScore        float64                        `json:"test_score"`
	AverageTaskScore float64                        `json:"average_task_score"`
	MedianTaskScore  float64                        `json:"median_task_score"`
	ScoreStdDev      float64                        `json:"score_stddev"`
	ByDifficulty     map[string]DifficultyAggregate `json:"by_difficulty"`
	FailureTaxonomy  map[string]int                 `json:"failure_taxonomy"`
}

// DifficultyAggregate summarizes one difficulty bucket.
type DifficultyAggregate struct {
	Tasks        int     `json:"tasks"`
	Passed       int     `json:"passed"`
	AverageScore float64 `json:"average_score"`
}

// AggregateScores computes weighted test score and pass rates. scores must
// contain one entry per attempted task, using the first attempt as primary.
// tasks is the complete set of selected tasks; unattempted tasks contribute
// zero to the weighted test score but remain in the denominator. taskPassAtK
// maps task ID to whether any attempt passed.
func AggregateScores(scores []TaskScore, tasks []task.Task, passAtK map[string]bool) Aggregate {
	aggregate := Aggregate{
		TotalTasks:      len(tasks),
		TasksAttempted:  len(scores),
		ByDifficulty:    make(map[string]DifficultyAggregate),
		FailureTaxonomy: emptyFailureTaxonomy(),
	}
	if aggregate.TotalTasks < len(scores) {
		aggregate.TotalTasks = len(scores)
	}

	selected := make(map[string]bool, len(tasks))
	var weightedSum, weightSum float64
	for _, spec := range tasks {
		if spec.ID != "" {
			selected[spec.ID] = true
		}
		weight := spec.Difficulty.Weight()
		if weight <= 0 {
			weight = 1
		}
		weightSum += float64(weight)
	}

	var taskScores []float64

	for _, score := range scores {
		taskScores = append(taskScores, score.Score)
		weight := score.Weight
		if weight <= 0 {
			weight = 1
		}
		weightedSum += float64(weight) * score.Score
		if !selected[score.TaskID] {
			selected[score.TaskID] = true
			weightSum += float64(weight)
		}

		if score.Passed {
			aggregate.TasksPassed++
		}
		bucket := aggregate.ByDifficulty[string(score.Difficulty)]
		bucket.Tasks++
		if score.Passed {
			bucket.Passed++
		}
		bucket.AverageScore += score.Score
		aggregate.ByDifficulty[string(score.Difficulty)] = bucket

		failure := score.Failure
		if failure == "" {
			failure = FailureNone
		}
		aggregate.FailureTaxonomy[failure]++
	}

	for name, bucket := range aggregate.ByDifficulty {
		if bucket.Tasks > 0 {
			bucket.AverageScore = round2(bucket.AverageScore / float64(bucket.Tasks))
		}
		aggregate.ByDifficulty[name] = bucket
	}

	if weightSum > 0 {
		aggregate.TestScore = round2(weightedSum / weightSum)
	}
	if len(taskScores) > 0 {
		var sum float64
		for _, score := range taskScores {
			sum += score
		}
		aggregate.AverageTaskScore = round2(sum / float64(len(taskScores)))
		sorted := append([]float64(nil), taskScores...)
		sort.Float64s(sorted)
		middle := len(sorted) / 2
		if len(sorted)%2 == 0 {
			aggregate.MedianTaskScore = round2((sorted[middle-1] + sorted[middle]) / 2)
		} else {
			aggregate.MedianTaskScore = round2(sorted[middle])
		}
		var variance float64
		for _, score := range sorted {
			delta := score - aggregate.AverageTaskScore
			variance += delta * delta
		}
		aggregate.ScoreStdDev = round2(math.Sqrt(variance / float64(len(sorted))))
	}

	if aggregate.TotalTasks > 0 {
		aggregate.PassRate = round4(float64(aggregate.TasksPassed) / float64(aggregate.TotalTasks))
		aggregate.PassAt1 = aggregate.PassRate
		passedAtK := 0
		for id, passed := range passAtK {
			if passed && (len(tasks) == 0 || selected[id]) {
				passedAtK++
			}
		}
		aggregate.TasksPassedAtK = passedAtK
		// passAtK only contains attempted tasks; unattempted tasks fail.
		aggregate.PassAtK = round4(float64(passedAtK) / float64(aggregate.TotalTasks))
	}
	return aggregate
}

// Scores is the scores object in run.json.
type Scores struct {
	OverallScore         float64                        `json:"overall_score"`
	TestScore            float64                        `json:"test_score"`
	MetadataCompleteness float64                        `json:"metadata_completeness"`
	RunQuality           float64                        `json:"run_quality"`
	RunQualityDetail     map[string]float64             `json:"run_quality_detail,omitempty"`
	Confidence           string                         `json:"confidence"`
	Provisional          bool                           `json:"provisional"`
	PassAt1              float64                        `json:"pass_at_1"`
	PassAtK              float64                        `json:"pass_at_k"`
	TasksPassedAt1       int                            `json:"tasks_passed_at_1"`
	TasksPassedAtK       int                            `json:"tasks_passed_at_k"`
	TasksTotal           int                            `json:"tasks_total"`
	ByDifficulty         map[string]DifficultyAggregate `json:"by_difficulty"`
	TieBreak             TieBreak                       `json:"tie_break"`
}

// TieBreak records tie-break inputs.
type TieBreak struct {
	HardTaskScore        float64 `json:"hard_task_score"`
	MetadataCompleteness float64 `json:"metadata_completeness"`
	BenchmarkWallS       float64 `json:"benchmark_wall_s"`
}

// FinalizeScores combines test aggregation, metadata and run quality.
func FinalizeScores(aggregate Aggregate, metadataCompleteness, runQuality float64, benchmarkWall time.Duration, scores []TaskScore) Scores {
	result := Scores{
		OverallScore:         aggregate.TestScore,
		TestScore:            aggregate.TestScore,
		MetadataCompleteness: round2(metadataCompleteness),
		RunQuality:           round2(runQuality),
		Confidence:           confidence(metadataCompleteness, runQuality),
		PassAt1:              aggregate.PassAt1,
		PassAtK:              aggregate.PassAtK,
		TasksPassedAt1:       aggregate.TasksPassed,
		TasksPassedAtK:       aggregate.TasksPassedAtK,
		TasksTotal:           aggregate.TotalTasks,
		ByDifficulty:         aggregate.ByDifficulty,
		TieBreak: TieBreak{
			HardTaskScore:        hardTaskScore(scores),
			MetadataCompleteness: round2(metadataCompleteness),
			BenchmarkWallS:       round2(benchmarkWall.Seconds()),
		},
	}
	if result.ByDifficulty == nil {
		result.ByDifficulty = make(map[string]DifficultyAggregate)
	}
	result.Provisional = metadataCompleteness < 70 || runQuality < 70
	return result
}

func hardTaskScore(scores []TaskScore) float64 {
	var weightedSum, weightSum float64
	for _, score := range scores {
		if score.Difficulty.Rank() < task.DifficultyMediumHard.Rank() {
			continue
		}
		weight := float64(score.Weight)
		if weight <= 0 {
			weight = 1
		}
		weightedSum += weight * score.Score
		weightSum += weight
	}
	if weightSum == 0 {
		return 0
	}
	return round2(weightedSum / weightSum)
}

func confidence(metadataCompleteness, runQuality float64) string {
	if metadataCompleteness >= 90 && runQuality >= 90 {
		return "high"
	}
	if metadataCompleteness >= 70 && runQuality >= 70 {
		return "medium"
	}
	return "low"
}

func emptyFailureTaxonomy() map[string]int {
	return map[string]int{
		FailureBuildError:      0,
		FailureRuntimeError:    0,
		FailureWrongOutput:     0,
		FailureTimeout:         0,
		FailureRefusal:         0,
		FailureTruncation:      0,
		FailureContextOverflow: 0,
		FailureInvalidResponse: 0,
		FailureOther:           0,
	}
}

func clamp(value, minimum, maximum float64) float64 {
	if value < minimum {
		return minimum
	}
	if value > maximum {
		return maximum
	}
	return value
}

func round2(value float64) float64 {
	return math.Round(value*100) / 100
}

func round4(value float64) float64 {
	return math.Round(value*10000) / 10000
}

func seconds(duration time.Duration) float64 {
	return round2(duration.Seconds())
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
