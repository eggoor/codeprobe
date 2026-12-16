package results

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ListRunPaths returns timestamped run directories under results/<model>,
// ordered from oldest to newest. Loose files are an error.
func ListRunPaths(modelResultsDir string) ([]string, error) {
	entries, err := os.ReadDir(modelResultsDir)
	if err != nil {
		return nil, fmt.Errorf("read model results directory: %w", err)
	}
	var paths []string
	for _, entry := range entries {
		path := filepath.Join(modelResultsDir, entry.Name())
		if !entry.IsDir() {
			return nil, fmt.Errorf("unexpected loose file in model results directory: %s", path)
		}
		if !runDirectoryPattern.MatchString(entry.Name()) {
			return nil, fmt.Errorf("unexpected directory in model results directory: %s", path)
		}
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths, nil
}

// Summary converts a run record into a comparison row.
func Summary(path string, record RunRecord) ComparisonRun {
	summary := ComparisonRun{
		Path:           path,
		ModelName:      record.ModelName,
		StartedAtUTC:   record.StartedAtUTC,
		EndedAtUTC:     record.EndedAtUTC,
		BenchmarkWallS: record.BenchmarkWallS,
		Status:         record.Status,
		PassedTasks:    record.Derived.TasksPassed,
		TotalTasks:     record.Derived.TasksAttempted,
	}
	if record.Scores != nil {
		summary.TestScore = record.Scores.TestScore
		summary.MetadataCompleteness = record.Scores.MetadataCompleteness
		summary.RunQuality = record.Scores.RunQuality
		summary.Confidence = record.Scores.Confidence
	}
	return summary
}

// Compare loads the given run directories for multi-run comparison.
func Compare(paths []string) ([]ComparisonRun, error) {
	runs := make([]ComparisonRun, 0, len(paths))
	for _, path := range paths {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return nil, fmt.Errorf("resolve %s: %w", path, err)
		}
		record, err := ReadRunRecord(absolute)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		runs = append(runs, Summary(absolute, record))
	}
	sort.SliceStable(runs, func(i, j int) bool {
		left, leftErr := time.Parse(time.RFC3339, runs[i].StartedAtUTC)
		right, rightErr := time.Parse(time.RFC3339, runs[j].StartedAtUTC)
		if leftErr == nil && rightErr == nil && !left.Equal(right) {
			return left.Before(right)
		}
		return runs[i].Path < runs[j].Path
	})
	return runs, nil
}

// ComparisonTable renders comparison rows as a Markdown table.
func ComparisonTable(runs []ComparisonRun) string {
	var builder strings.Builder
	builder.WriteString("| Run | Status | Test score | Metadata | Run quality | Confidence | Passed | Benchmark wall |\n")
	builder.WriteString("|---|---|---:|---:|---:|---|---:|---:|\n")
	for _, run := range runs {
		fmt.Fprintf(
			&builder,
			"| %s | %s | %.2f | %.2f | %.2f | %s | %d/%d | %.2fs |\n",
			filepath.Base(filepath.Dir(run.Path))+"/"+filepath.Base(run.Path),
			run.Status,
			run.TestScore,
			run.MetadataCompleteness,
			run.RunQuality,
			run.Confidence,
			run.PassedTasks,
			run.TotalTasks,
			run.BenchmarkWallS,
		)
	}
	return builder.String()
}

// LatestRun returns the newest run path under a model results directory.
func LatestRun(modelResultsDir string) (string, error) {
	paths, err := ListRunPaths(modelResultsDir)
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", fmt.Errorf("no runs found in %s", modelResultsDir)
	}
	return paths[len(paths)-1], nil
}
