package results

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ComparableRun is a run loaded for leaderboard aggregation. Path is relative
// to the results root when loaded by LoadAllRuns.
type ComparableRun struct {
	Path string    `json:"path"`
	Run  RunRecord `json:"run"`
}

// LeaderboardFilter narrows a leaderboard to a single stack.
type LeaderboardFilter struct {
	Stack string `json:"stack,omitempty"`
}

// Leaderboard is a cross-model ranking split into comparable cohorts.
type Leaderboard struct {
	Cohorts  []LeaderboardCohort `json:"cohorts"`
	Excluded map[string]int      `json:"excluded"`
}

// LeaderboardCohort groups runs with the same stack and task set.
type LeaderboardCohort struct {
	Stack         string             `json:"stack"`
	TaskSetSHA256 string             `json:"task_set_sha256"`
	TasksTotal    int                `json:"tasks_total"`
	Entries       []LeaderboardEntry `json:"entries"`
}

// LeaderboardEntry summarizes all runs for one model within a cohort.
type LeaderboardEntry struct {
	Rank                     int      `json:"rank"`
	ModelName                string   `json:"model_name"`
	Runs                     int      `json:"runs"`
	MeanOverallScore         float64  `json:"mean_overall_score"`
	StdDevOverallScore       *float64 `json:"stddev_overall_score"`
	MinOverallScore          float64  `json:"min_overall_score"`
	MaxOverallScore          float64  `json:"max_overall_score"`
	MeanPassAt1              float64  `json:"mean_pass_at_1"`
	MeanHardTaskScore        float64  `json:"mean_hard_task_score"`
	MeanMetadataCompleteness float64  `json:"mean_metadata_completeness"`
	MeanRunQuality           float64  `json:"mean_run_quality"`
	MeanBenchmarkWallS       float64  `json:"mean_benchmark_wall_s"`
	MeanGenerationTokensPerS *float64 `json:"mean_generation_tokens_per_s"`
	MeanTTFTMS               *float64 `json:"mean_ttft_ms"`
	LowestConfidence         string   `json:"lowest_confidence"`
	Provisional              bool     `json:"provisional"`
	LatestRun                string   `json:"latest_run"`
}

// LoadAllRuns loads every readable run.json under resultsRoot. Unreadable
// model directories or runs are reported as warnings instead of aborting.
func LoadAllRuns(resultsRoot string) ([]ComparableRun, []string, error) {
	entries, err := os.ReadDir(resultsRoot)
	if err != nil {
		return nil, nil, fmt.Errorf("read results root: %w", err)
	}
	var runs []ComparableRun
	var warnings []string
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		modelDir := filepath.Join(resultsRoot, entry.Name())
		paths, err := ListRunPaths(modelDir)
		if err != nil {
			warnings = append(warnings, relativeWarningPath(resultsRoot, modelDir)+": "+err.Error())
			continue
		}
		for _, path := range paths {
			record, err := ReadRunRecord(path)
			if err != nil {
				warnings = append(warnings, relativeWarningPath(resultsRoot, path)+": "+err.Error())
				continue
			}
			runs = append(runs, ComparableRun{
				Path: relativeWarningPath(resultsRoot, path),
				Run:  record,
			})
		}
	}
	return runs, warnings, nil
}

func relativeWarningPath(root, path string) string {
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return relative
}

type leaderboardKey struct {
	stack string
	hash  string
}

type cohortAccumulator struct {
	stack      string
	hash       string
	tasksTotal int
	models     map[string]*modelAccumulator
}

type modelAccumulator struct {
	name  string
	runs  []ComparableRun
	paths []string
}

// BuildLeaderboard aggregates runs into comparable cohorts and ranks models.
func BuildLeaderboard(runs []ComparableRun, filter LeaderboardFilter) Leaderboard {
	leaderboard := Leaderboard{
		Cohorts:  make([]LeaderboardCohort, 0),
		Excluded: make(map[string]int),
	}
	cohorts := make(map[leaderboardKey]*cohortAccumulator)
	for _, run := range runs {
		record := run.Run
		status := strings.TrimSpace(record.Status)
		if status != StatusCompleted {
			reason := status
			if reason == "" {
				reason = "unknown"
			}
			leaderboard.Excluded[reason]++
			continue
		}
		if record.Scores == nil {
			leaderboard.Excluded["missing_scores"]++
			continue
		}
		stack := "unknown"
		if record.Settings.Stack != nil && record.Settings.Stack.ID != "" {
			stack = record.Settings.Stack.ID
		}
		if filter.Stack != "" && stack != filter.Stack {
			continue
		}
		hash := record.Settings.TaskSetSHA256
		if hash == "" {
			hash = "unrecorded"
		}
		key := leaderboardKey{stack: stack, hash: hash}
		cohort := cohorts[key]
		if cohort == nil {
			cohort = &cohortAccumulator{
				stack:  stack,
				hash:   hash,
				models: make(map[string]*modelAccumulator),
			}
			cohorts[key] = cohort
		}
		if tasks := record.Scores.TasksTotal; tasks > cohort.tasksTotal {
			cohort.tasksTotal = tasks
		}
		if tasks := record.Derived.TasksAttempted; tasks > cohort.tasksTotal {
			cohort.tasksTotal = tasks
		}
		modelName := record.ModelName
		if modelName == "" {
			modelName = filepath.Base(filepath.Dir(run.Path))
		}
		model := cohort.models[modelName]
		if model == nil {
			model = &modelAccumulator{name: modelName}
			cohort.models[modelName] = model
		}
		model.runs = append(model.runs, run)
	}

	for _, cohort := range cohorts {
		result := LeaderboardCohort{
			Stack:         cohort.stack,
			TaskSetSHA256: cohort.hash,
			TasksTotal:    cohort.tasksTotal,
			Entries:       make([]LeaderboardEntry, 0, len(cohort.models)),
		}
		for _, model := range cohort.models {
			result.Entries = append(result.Entries, buildLeaderboardEntry(model))
		}
		sortLeaderboardEntries(result.Entries)
		for index := range result.Entries {
			result.Entries[index].Rank = index + 1
		}
		leaderboard.Cohorts = append(leaderboard.Cohorts, result)
	}
	sort.Slice(leaderboard.Cohorts, func(i, j int) bool {
		left, right := leaderboard.Cohorts[i], leaderboard.Cohorts[j]
		if len(left.Entries) != len(right.Entries) {
			return len(left.Entries) > len(right.Entries)
		}
		if left.Stack != right.Stack {
			return left.Stack < right.Stack
		}
		return left.TaskSetSHA256 < right.TaskSetSHA256
	})
	return leaderboard
}

func buildLeaderboardEntry(model *modelAccumulator) LeaderboardEntry {
	entry := LeaderboardEntry{
		ModelName: model.name,
		Runs:      len(model.runs),
	}
	var (
		sumOverall    float64
		sumPassAt1    float64
		sumHard       float64
		sumMetadata   float64
		sumQuality    float64
		sumWall       float64
		generationSum float64
		generationN   int
		ttftSum       float64
		ttftN         int
		lowestRank    int
		latestSet     bool
		latestTime    time.Time
		latestHasTime bool
	)
	for index, comparable := range model.runs {
		record := comparable.Run
		scores := record.Scores
		overall := scores.OverallScore
		if index == 0 || overall < entry.MinOverallScore {
			entry.MinOverallScore = overall
		}
		if index == 0 || overall > entry.MaxOverallScore {
			entry.MaxOverallScore = overall
		}
		sumOverall += overall
		sumPassAt1 += scores.PassAt1
		sumHard += scores.TieBreak.HardTaskScore
		sumMetadata += scores.MetadataCompleteness
		sumQuality += scores.RunQuality
		sumWall += record.BenchmarkWallS
		if record.Throughput.GenerationTokensPerS > 0 {
			generationSum += record.Throughput.GenerationTokensPerS
			generationN++
		}
		if record.Timing.TTFTMS.Count > 0 || record.Timing.TTFTMS.Mean > 0 {
			ttftSum += record.Timing.TTFTMS.Mean
			ttftN++
		}
		if scores.Provisional {
			entry.Provisional = true
		}
		rank := confidenceRank(scores.Confidence)
		if index == 0 || rank < lowestRank {
			lowestRank = rank
			entry.LowestConfidence = scores.Confidence
		}
		if isLaterRun(comparable, latestSet, latestTime, latestHasTime, entry.LatestRun) {
			entry.LatestRun = comparable.Path
			latestSet = true
			latestHasTime = false
			if parsed, err := time.Parse(time.RFC3339, record.StartedAtUTC); err == nil {
				latestTime = parsed
				latestHasTime = true
			}
		}
	}
	n := float64(entry.Runs)
	entry.MeanOverallScore = sumOverall / n
	entry.MeanPassAt1 = sumPassAt1 / n
	entry.MeanHardTaskScore = sumHard / n
	entry.MeanMetadataCompleteness = sumMetadata / n
	entry.MeanRunQuality = sumQuality / n
	entry.MeanBenchmarkWallS = sumWall / n
	if entry.Runs >= 2 {
		var variance float64
		for _, comparable := range model.runs {
			delta := comparable.Run.Scores.OverallScore - entry.MeanOverallScore
			variance += delta * delta
		}
		stddev := math.Sqrt(variance / float64(entry.Runs-1))
		entry.StdDevOverallScore = &stddev
	}
	if generationN > 0 {
		value := generationSum / float64(generationN)
		entry.MeanGenerationTokensPerS = &value
	}
	if ttftN > 0 {
		value := ttftSum / float64(ttftN)
		entry.MeanTTFTMS = &value
	}
	return entry
}

func isLaterRun(comparable ComparableRun, hasLatest bool, latestTime time.Time, latestHasTime bool, latestPath string) bool {
	if !hasLatest {
		return true
	}
	parsed, err := time.Parse(time.RFC3339, comparable.Run.StartedAtUTC)
	if err != nil {
		if latestHasTime {
			return false
		}
		return comparable.Path > latestPath
	}
	if !latestHasTime {
		return true
	}
	if !parsed.Equal(latestTime) {
		return parsed.After(latestTime)
	}
	return comparable.Path > latestPath
}

func confidenceRank(confidence string) int {
	switch confidence {
	case "low":
		return 1
	case "medium":
		return 2
	case "high":
		return 3
	default:
		return 0
	}
}

func sortLeaderboardEntries(entries []LeaderboardEntry) {
	sort.SliceStable(entries, func(i, j int) bool {
		left, right := entries[i], entries[j]
		if a, b := roundTo2(left.MeanOverallScore), roundTo2(right.MeanOverallScore); a != b {
			return a > b
		}
		if a, b := roundTo2(left.MeanHardTaskScore), roundTo2(right.MeanHardTaskScore); a != b {
			return a > b
		}
		if a, b := roundTo2(left.MeanMetadataCompleteness), roundTo2(right.MeanMetadataCompleteness); a != b {
			return a > b
		}
		if left.MeanBenchmarkWallS != right.MeanBenchmarkWallS {
			return left.MeanBenchmarkWallS < right.MeanBenchmarkWallS
		}
		return left.ModelName < right.ModelName
	})
}

func roundTo2(value float64) float64 {
	return math.Round(value*100) / 100
}

// formatExcludedRuns formats the excluded runs line.
// Returns empty string if there are no excluded runs.
func formatExcludedRuns(excluded map[string]int) string {
	if len(excluded) == 0 {
		return ""
	}
	var reasons []string
	for reason := range excluded {
		reasons = append(reasons, reason)
	}
	sort.Strings(reasons)
	var reasonStrs []string
	for _, reason := range reasons {
		reasonStrs = append(reasonStrs, fmt.Sprintf("%s %d", reason, excluded[reason]))
	}
	return fmt.Sprintf("Excluded runs: %s.\n", strings.Join(reasonStrs, ", "))
}

// RenderLeaderboard renders the leaderboard as Markdown.
func RenderLeaderboard(leaderboard Leaderboard) string {
	var builder strings.Builder
	builder.WriteString("# Leaderboard\n\n")

	if len(leaderboard.Cohorts) == 0 {
		builder.WriteString("No completed runs to show.\n\n")
		excludedLine := formatExcludedRuns(leaderboard.Excluded)
		if excludedLine != "" {
			builder.WriteString(excludedLine)
		}
		return builder.String()
	}

	anyProvisional := false
	for _, cohort := range leaderboard.Cohorts {
		hash := cohort.TaskSetSHA256
		if len(hash) > 12 {
			hash = hash[:12]
		}
		fmt.Fprintf(&builder, "## Stack `%s` · task set `%s` · %d tasks\n\n", cohort.Stack, hash, cohort.TasksTotal)
		builder.WriteString("| Rank | Model | Runs | Overall | Pass@1 | Hard tasks | Metadata | Run quality | Benchmark wall (s) | Generation tok/s | TTFT (ms) | Confidence |\n")
		builder.WriteString("|---:|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---|\n")
		for _, entry := range cohort.Entries {
			model := escapeTableCell(entry.ModelName)
			if entry.Provisional {
				model += "\\*"
				anyProvisional = true
			}
			fmt.Fprintf(
				&builder,
				"| %d | %s | %d | %.2f ± %s | %.2f | %.2f | %.2f | %.2f | %.2f | %s | %s | %s |\n",
				entry.Rank,
				model,
				entry.Runs,
				entry.MeanOverallScore,
				formatDeviation(entry.StdDevOverallScore),
				entry.MeanPassAt1,
				entry.MeanHardTaskScore,
				entry.MeanMetadataCompleteness,
				entry.MeanRunQuality,
				entry.MeanBenchmarkWallS,
				formatOptionalFloat(entry.MeanGenerationTokensPerS),
				formatOptionalFloat(entry.MeanTTFTMS),
				entry.LowestConfidence,
			)
		}
		builder.WriteString("\n")
	}
	if anyProvisional {
		builder.WriteString("\\* Provisional entry: metadata completeness or run quality is below 70.\n\n")
	}
	excludedLine := formatExcludedRuns(leaderboard.Excluded)
	if excludedLine != "" {
		builder.WriteString(excludedLine + "\n")
	}
	builder.WriteString("Generation tokens/s and TTFT depend on hardware and server configuration and never affect the rank.\n")
	return builder.String()
}

func formatDeviation(value *float64) string {
	if value == nil {
		return "n/a"
	}
	return fmt.Sprintf("%.2f", *value)
}

func formatOptionalFloat(value *float64) string {
	if value == nil {
		return "n/a"
	}
	return fmt.Sprintf("%.2f", *value)
}

func escapeTableCell(value string) string {
	return strings.ReplaceAll(value, "|", `\|`)
}
