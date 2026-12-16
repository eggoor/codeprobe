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
