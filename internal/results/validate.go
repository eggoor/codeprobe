package results

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/eggoor/codeprobe/internal/scoring"
)

var runDirectoryPattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}_\d{2}-\d{2}-\d{2}(\.\d{6})?Z$`)

var requiredTaskFiles = []string{
	"prompt.md",
	"response.md",
	"build.log",
	"test.log",
	"timing.json",
	"score.json",
	"notes.md",
}

// ValidateRun validates one timestamped run directory.
func ValidateRun(runPath string) ValidationReport {
	report := ValidationReport{Path: runPath}
	addError := func(format string, args ...any) {
		report.Errors = append(report.Errors, fmt.Sprintf(format, args...))
	}
	addWarning := func(format string, args ...any) {
		report.Warnings = append(report.Warnings, fmt.Sprintf(format, args...))
	}

	info, err := os.Stat(runPath)
	if err != nil {
		addError("inspect run directory: %v", err)
		return report
	}
	if !info.IsDir() {
		addError("run path is not a directory")
		return report
	}
	absolute, err := filepath.Abs(runPath)
	if err != nil {
		addError("resolve run directory: %v", err)
		return report
	}

	record, err := ReadRunRecord(absolute)
	if err != nil {
		addError("%v", err)
		return report
	}
	report.Run = &record

	if record.SchemaVersion != SchemaVersion {
		addError("unsupported schema_version %d (want %d)", record.SchemaVersion, SchemaVersion)
	}
	if record.ModelName == "" {
		addError("model_name is empty")
	}
	if filepath.Base(filepath.Dir(absolute)) != record.ModelName {
		addError("model_name %q does not match parent results directory %q", record.ModelName, filepath.Base(filepath.Dir(absolute)))
	}
	if !runDirectoryPattern.MatchString(filepath.Base(absolute)) {
		addError("run directory name %q is not a UTC timestamp in YYYY-MM-DD_HH-MM-SSZ format", filepath.Base(absolute))
	}
	if _, err := time.Parse(time.RFC3339, record.StartedAtUTC); err != nil {
		addError("started_at_utc is not RFC 3339: %v", err)
	}
	if record.EndedAtUTC != "" {
		if _, err := time.Parse(time.RFC3339, record.EndedAtUTC); err != nil {
			addError("ended_at_utc is not RFC 3339: %v", err)
		}
	}
	if record.TotalWallS < 0 || record.MetadataCollectionS < 0 ||
		record.BenchmarkWallS < 0 || record.ScoringWallS < 0 {
		addError("wall-time values must not be negative")
	}
	if record.Status != StatusRunning && record.Status != StatusCompleted && record.Status != StatusFailed {
		addError("invalid status %q", record.Status)
	}
	if record.Scores != nil {
		validateScores(&report, record.Scores)
	} else if record.Status == StatusCompleted {
		addError("completed run has null scores")
	}
	if record.Status == StatusFailed && record.Error == "" {
		addWarning("failed run does not record an error message")
	}
	if record.Derived.TasksAttempted < 0 || record.Derived.TasksPassed < 0 ||
		record.Derived.TasksPassed > record.Derived.TasksAttempted {
		addError("invalid derived task counts")
	}
	if record.Derived.PassAt1 < 0 || record.Derived.PassAt1 > 1 ||
		record.Derived.PassAtK < 0 || record.Derived.PassAtK > 1 {
		addError("pass@1 and pass@K must be in [0,1]")
	}

	required := []string{
		"run.json",
		"summary.md",
		"metadata-score.json",
		record.Artifacts.TesteeEnvironment,
		record.Artifacts.TesteeModel,
		record.Artifacts.TesteeServer,
		record.Artifacts.ExaminerEnvironment,
		record.Artifacts.ExaminerModel,
		record.Artifacts.ExaminerServer,
		record.Artifacts.ExaminerStats,
	}
	for _, relative := range required {
		if strings.TrimSpace(relative) == "" {
			addError("artifact path is empty")
			continue
		}
		absolutePath := filepath.Join(absolute, filepath.FromSlash(relative))
		data, err := os.ReadFile(absolutePath)
		if err != nil {
			addError("missing artifact %s: %v", relative, err)
			continue
		}
		if !utf8.Valid(data) {
			addError("artifact %s is not valid UTF-8", relative)
		}
		if strings.HasSuffix(relative, ".json") && !json.Valid(data) {
			addError("artifact %s is not valid JSON", relative)
		}
	}

	metadataPath := filepath.Join(absolute, "metadata-score.json")
	if data, err := os.ReadFile(metadataPath); err == nil {
		var metadata struct {
			Total float64 `json:"total"`
		}
		if err := json.Unmarshal(data, &metadata); err != nil {
			addError("decode metadata-score.json: %v", err)
		} else if metadata.Total < 0 || metadata.Total > 100 {
			addError("metadata-score.json total %v is outside [0,100]", metadata.Total)
		}
	}

	rawDir := filepath.Join(absolute, "raw")
	for _, name := range []string{"commands", "server", "model"} {
		if info, err := os.Stat(filepath.Join(rawDir, name)); err != nil || !info.IsDir() {
			addError("missing raw/%s evidence directory", name)
		}
	}

	tasksDir := filepath.Join(absolute, "tasks")
	entries, err := os.ReadDir(tasksDir)
	if err != nil {
		addError("read tasks directory: %v", err)
	} else {
		taskCount := 0
		for _, entry := range entries {
			if !entry.IsDir() {
				addWarning("loose file in tasks directory: %s", entry.Name())
				continue
			}
			taskCount++
			validateTaskDirectory(&report, tasksDir, entry.Name())
		}
		if taskCount == 0 {
			addError("run contains no task artifacts")
		}
	}

	if summary, err := os.ReadFile(filepath.Join(absolute, "summary.md")); err == nil &&
		strings.TrimSpace(string(summary)) == "" {
		addError("summary.md is empty")
	}

	report.Valid = len(report.Errors) == 0
	return report
}

func validateScores(report *ValidationReport, scores *scoring.Scores) {
	addError := func(format string, args ...any) {
		report.Errors = append(report.Errors, fmt.Sprintf(format, args...))
	}
	for name, value := range map[string]float64{
		"overall_score":         scores.OverallScore,
		"test_score":            scores.TestScore,
		"metadata_completeness": scores.MetadataCompleteness,
		"run_quality":           scores.RunQuality,
	} {
		if value < 0 || value > 100 {
			addError("%s %v is outside [0,100]", name, value)
		}
	}
	if scores.OverallScore != scores.TestScore {
		addError("overall_score must equal test_score")
	}
	if scores.PassAt1 < 0 || scores.PassAt1 > 1 {
		addError("scores.pass_at_1 %v is outside [0,1]", scores.PassAt1)
	}
	if scores.PassAtK < 0 || scores.PassAtK > 1 {
		addError("scores.pass_at_k %v is outside [0,1]", scores.PassAtK)
	}
	if scores.Confidence != "high" && scores.Confidence != "medium" && scores.Confidence != "low" {
		addError("invalid confidence %q", scores.Confidence)
	}
	if scores.RunQuality < 70 && !scores.Provisional {
		addError("run_quality below 70 requires provisional=true")
	}
	if scores.MetadataCompleteness < 70 && !scores.Provisional {
		addError("metadata_completeness below 70 requires provisional=true")
	}
}

func validateTaskDirectory(report *ValidationReport, tasksDir, name string) {
	addError := func(format string, args ...any) {
		report.Errors = append(report.Errors, fmt.Sprintf(format, args...))
	}
	taskDir := filepath.Join(tasksDir, name)
	for _, required := range requiredTaskFiles {
		data, err := os.ReadFile(filepath.Join(taskDir, required))
		if err != nil {
			addError("task %s: missing %s", name, required)
			continue
		}
		if !utf8.Valid(data) {
			addError("task %s: %s is not valid UTF-8", name, required)
		}
		if strings.HasSuffix(required, ".json") && !json.Valid(data) {
			addError("task %s: %s is not valid JSON", name, required)
		}
	}
	if info, err := os.Stat(filepath.Join(taskDir, "code")); err != nil || !info.IsDir() {
		addError("task %s: missing code directory", name)
	}

	var timing TaskTiming
	if data, err := os.ReadFile(filepath.Join(taskDir, "timing.json")); err == nil {
		if err := json.Unmarshal(data, &timing); err != nil {
			addError("task %s: decode timing.json: %v", name, err)
		} else {
			if timing.TaskID != name {
				addError("task %s: timing task_id %q does not match directory", name, timing.TaskID)
			}
			if timing.TaskWallS < 0 || timing.BuildS < 0 || timing.RunS < 0 {
				addError("task %s: timing contains negative durations", name)
			}
			if timing.SourceFiles < 0 || timing.SourceBytes < 0 {
				addError("task %s: timing contains negative source counts", name)
			}
		}
	}

	var score struct {
		TaskID string  `json:"task_id"`
		Score  float64 `json:"score"`
		Passed bool    `json:"passed"`
	}
	if data, err := os.ReadFile(filepath.Join(taskDir, "score.json")); err == nil {
		if err := json.Unmarshal(data, &score); err != nil {
			addError("task %s: decode score.json: %v", name, err)
		} else {
			if score.TaskID != name {
				addError("task %s: score task_id %q does not match directory", name, score.TaskID)
			}
			if score.Score < 0 || score.Score > 100 {
				addError("task %s: score %v is outside [0,100]", name, score.Score)
			}
			if !score.Passed && score.Score > 69 {
				addError("task %s: failed task score %v exceeds the 69 cap", name, score.Score)
			}
		}
	}
}

// ValidateModelDir validates every run under results/<model>/ and rejects loose
// files in that directory.
func ValidateModelDir(modelPath string) []ValidationReport {
	var reports []ValidationReport
	entries, err := os.ReadDir(modelPath)
	if err != nil {
		return []ValidationReport{{
			Path:   modelPath,
			Valid:  false,
			Errors: []string{fmt.Sprintf("read model results directory: %v", err)},
		}}
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			reports = append(reports, ValidationReport{
				Path:   filepath.Join(modelPath, entry.Name()),
				Valid:  false,
				Errors: []string{"loose file in model results directory"},
			})
			continue
		}
		reports = append(reports, ValidateRun(filepath.Join(modelPath, entry.Name())))
	}
	return reports
}
