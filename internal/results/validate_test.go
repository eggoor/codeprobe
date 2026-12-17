package results

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eggoor/codeprobe/internal/scoring"
)

func TestValidateRunRejectsMissingArtifacts(t *testing.T) {
	root := t.TempDir()
	run, err := Create(root, "demo-model", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	record := RunRecord{
		SchemaVersion: SchemaVersion,
		Status:        StatusCompleted,
		ModelName:     "demo-model",
		ModelDir:      "models/demo-model",
		StartedAtUTC:  run.Timestamp,
		EndedAtUTC:    time.Now().UTC().Format(time.RFC3339),
		Scores: &scoring.Scores{
			OverallScore:         50,
			TestScore:            50,
			MetadataCompleteness: 50,
			RunQuality:           50,
			Confidence:           "low",
			Provisional:          true,
		},
		Artifacts: DefaultArtifacts(),
		Derived:   Derived{FailureTaxonomy: map[string]int{}},
	}
	if err := run.WriteJSON("run.json", record); err != nil {
		t.Fatal(err)
	}

	report := ValidateRun(run.Path)
	if report.Valid {
		t.Fatal("ValidateRun() accepted a run without required artifacts")
	}
	if len(report.Errors) == 0 {
		t.Fatal("ValidateRun() recorded no errors")
	}
}

func TestValidateModelDirRejectsLooseFiles(t *testing.T) {
	root := t.TempDir()
	modelDir := filepath.Join(root, "demo-model")
	if err := os.MkdirAll(modelDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(modelDir, "loose.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	reports := ValidateModelDir(modelDir)
	if len(reports) != 1 || reports[0].Valid {
		t.Fatalf("reports = %+v, want one invalid report", reports)
	}
}

func TestRunDirectoryPatternAcceptsOnlyNewFormat(t *testing.T) {
	for _, name := range []string{
		"2026-12-15_12-34-56Z",
		"2026-12-15_12-34-56.000001Z",
	} {
		if !runDirectoryPattern.MatchString(name) {
			t.Errorf("runDirectoryPattern rejected %q", name)
		}
	}
	for _, name := range []string{
		"2026-12-15T12:34:56Z",
		"2026-12-15_12-34-56.1Z",
		"2026-12-15_12-34-56.1234567Z",
		"2026-12-15T12-34-56Z",
	} {
		if runDirectoryPattern.MatchString(name) {
			t.Errorf("runDirectoryPattern accepted %q", name)
		}
	}
}

func TestListRunPathsOrdersByTimestamp(t *testing.T) {
	root := t.TempDir()
	modelDir := filepath.Join(root, "demo-model")
	for _, name := range []string{
		"2026-12-15_12-34-57Z",
		"2026-12-15_12-34-56.000001Z",
		"2026-12-15_12-34-56Z",
	} {
		if err := os.MkdirAll(filepath.Join(modelDir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	paths, err := ListRunPaths(modelDir)
	if err != nil {
		t.Fatalf("ListRunPaths() error = %v", err)
	}
	want := []string{
		filepath.Join(modelDir, "2026-12-15_12-34-56Z"),
		filepath.Join(modelDir, "2026-12-15_12-34-56.000001Z"),
		filepath.Join(modelDir, "2026-12-15_12-34-57Z"),
	}
	if len(paths) != len(want) {
		t.Fatalf("ListRunPaths() = %v, want %v", paths, want)
	}
	for i := range want {
		if paths[i] != want[i] {
			t.Errorf("ListRunPaths()[%d] = %q, want %q", i, paths[i], want[i])
		}
	}
	latest, err := LatestRun(modelDir)
	if err != nil {
		t.Fatalf("LatestRun() error = %v", err)
	}
	if latest != want[len(want)-1] {
		t.Errorf("LatestRun() = %q, want %q", latest, want[len(want)-1])
	}
}

func TestLatestRunSameSecondCollision(t *testing.T) {
	modelDir := filepath.Join(t.TempDir(), "demo-model")
	for _, name := range []string{
		"2026-12-15_12-34-56.000001Z",
		"2026-12-15_12-34-56Z",
	} {
		if err := os.MkdirAll(filepath.Join(modelDir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	latest, err := LatestRun(modelDir)
	if err != nil {
		t.Fatalf("LatestRun() error = %v", err)
	}
	want := filepath.Join(modelDir, "2026-12-15_12-34-56.000001Z")
	if latest != want {
		t.Errorf("LatestRun() = %q, want %q", latest, want)
	}
}

func TestListRunPathsRejectsOldFormatAndImpossibleDate(t *testing.T) {
	for _, name := range []string{
		"2026-12-15T12:34:56Z",
		"2026-13-15_12-34-56Z",
	} {
		modelDir := filepath.Join(t.TempDir(), "demo-model")
		if err := os.MkdirAll(filepath.Join(modelDir, name), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := ListRunPaths(modelDir); err == nil {
			t.Errorf("ListRunPaths() accepted %q", name)
		}
	}
}

func TestComparisonTableRendersRows(t *testing.T) {
	table := ComparisonTable([]ComparisonRun{
		{ModelName: "low", Path: "/runs/low", TestScore: 10, TotalTasks: 1},
		{ModelName: "high", Path: "/runs/high", TestScore: 90, TotalTasks: 1},
	})
	if table == "" {
		t.Fatal("ComparisonTable() returned an empty table")
	}
	for _, want := range []string{"low", "high", "90.00"} {
		if !strings.Contains(table, want) {
			t.Fatalf("comparison table does not contain %q:\n%s", want, table)
		}
	}
}
