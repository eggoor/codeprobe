package cli

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eggoor/codeprobe/internal/results"
	"github.com/eggoor/codeprobe/internal/scoring"
)

func leaderboardWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, name := range []string{"AGENTS.md", "go.mod"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("test"), 0o600); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "results"), 0o700); err != nil {
		t.Fatalf("create results directory: %v", err)
	}
	return root
}

func writeLeaderboardRun(t *testing.T, root, model, runDir string, record results.RunRecord) {
	t.Helper()
	directory := filepath.Join(root, "results", model, runDir)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatalf("create run directory: %v", err)
	}
	data, err := json.Marshal(record)
	if err != nil {
		t.Fatalf("marshal run.json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(directory, "run.json"), data, 0o600); err != nil {
		t.Fatalf("write run.json: %v", err)
	}
}

func cliLeaderboardRecord(model string, overall float64) results.RunRecord {
	return results.RunRecord{
		SchemaVersion:  results.SchemaVersion,
		Status:         results.StatusCompleted,
		ModelName:      model,
		StartedAtUTC:   "2026-12-16T12:00:00Z",
		EndedAtUTC:     "2026-12-16T12:10:00Z",
		BenchmarkWallS: 10,
		Settings: results.Settings{
			Stack:         &results.StackRecord{ID: "go"},
			TaskSetSHA256: "abcdef1234567890abcdef",
		},
		Scores: &scoring.Scores{
			OverallScore:         overall,
			PassAt1:              0.5,
			MetadataCompleteness: 85,
			RunQuality:           80,
			Confidence:           "medium",
			TasksTotal:           10,
			TieBreak: scoring.TieBreak{
				HardTaskScore:        60,
				MetadataCompleteness: 85,
				BenchmarkWallS:       10,
			},
		},
		Derived: results.Derived{TasksAttempted: 10},
	}
}

func captureExecute(t *testing.T, args []string) (string, string, error) {
	t.Helper()
	stdoutReader, stdoutWriter, err := os.Pipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	stderrReader, stderrWriter, err := os.Pipe()
	if err != nil {
		t.Fatalf("stderr pipe: %v", err)
	}
	originalStdout, originalStderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = stdoutWriter, stderrWriter
	runErr := ExecuteArgs(args)
	os.Stdout, os.Stderr = originalStdout, originalStderr
	if err := stdoutWriter.Close(); err != nil {
		t.Fatalf("close stdout: %v", err)
	}
	if err := stderrWriter.Close(); err != nil {
		t.Fatalf("close stderr: %v", err)
	}
	stdout, err := io.ReadAll(stdoutReader)
	if err != nil {
		t.Fatalf("read stdout: %v", err)
	}
	stderr, err := io.ReadAll(stderrReader)
	if err != nil {
		t.Fatalf("read stderr: %v", err)
	}
	if err := stdoutReader.Close(); err != nil {
		t.Fatalf("close stdout reader: %v", err)
	}
	if err := stderrReader.Close(); err != nil {
		t.Fatalf("close stderr reader: %v", err)
	}
	return string(stdout), string(stderr), runErr
}

func TestExecuteResultsLeaderboardMarkdown(t *testing.T) {
	root := leaderboardWorkspace(t)
	writeLeaderboardRun(t, root, "model-a", "2026-12-16_12-00-00Z", cliLeaderboardRecord("model-a", 85))
	writeLeaderboardRun(t, root, "model-b", "2026-12-16_12-00-00Z", cliLeaderboardRecord("model-b", 75))
	failed := cliLeaderboardRecord("model-a", 0)
	failed.Status = results.StatusFailed
	writeLeaderboardRun(t, root, "model-a", "2026-12-17_12-00-00Z", failed)

	stdout, stderr, err := captureExecute(t, []string{"results", "leaderboard", "--root", root})
	if err != nil {
		t.Fatalf("results leaderboard error = %v", err)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
	for _, want := range []string{
		"# Leaderboard",
		"Stack `go`",
		"`abcdef123456`",
		"| 1 | model-a | 1 |",
		"| 2 | model-b | 1 |",
		"never affect the rank",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}

	stdout, _, err = captureExecute(t, []string{"results", "leaderboard", "--root", root, "--stack", "other"})
	if err != nil {
		t.Fatalf("filtered leaderboard error = %v", err)
	}
	if !strings.Contains(stdout, "No completed runs to show.") {
		t.Errorf("filtered stdout = %q", stdout)
	}
}

func TestExecuteResultsLeaderboardJSON(t *testing.T) {
	root := leaderboardWorkspace(t)
	writeLeaderboardRun(t, root, "model-a", "2026-12-16_12-00-00Z", cliLeaderboardRecord("model-a", 85))
	writeLeaderboardRun(t, root, "model-b", "2026-12-16_12-00-00Z", cliLeaderboardRecord("model-b", 75))
	failed := cliLeaderboardRecord("model-a", 0)
	failed.Status = results.StatusFailed
	writeLeaderboardRun(t, root, "model-a", "2026-12-17_12-00-00Z", failed)

	stdout, _, err := captureExecute(t, []string{"results", "leaderboard", "--root", root, "--json"})
	if err != nil {
		t.Fatalf("results leaderboard --json error = %v", err)
	}
	var leaderboard results.Leaderboard
	if err := json.Unmarshal([]byte(stdout), &leaderboard); err != nil {
		t.Fatalf("decode JSON output: %v\n%s", err, stdout)
	}
	if len(leaderboard.Cohorts) != 1 || len(leaderboard.Cohorts[0].Entries) != 2 {
		t.Fatalf("leaderboard cohorts = %+v", leaderboard.Cohorts)
	}
	if leaderboard.Cohorts[0].Entries[0].ModelName != "model-a" {
		t.Errorf("first entry = %+v", leaderboard.Cohorts[0].Entries[0])
	}
	if leaderboard.Excluded[results.StatusFailed] != 1 {
		t.Errorf("excluded = %v", leaderboard.Excluded)
	}
}

func TestExecuteResultsLeaderboardEmptyAndWarnings(t *testing.T) {
	root := leaderboardWorkspace(t)
	stdout, stderr, err := captureExecute(t, []string{"results", "leaderboard", "--root", root})
	if err != nil {
		t.Fatalf("empty leaderboard error = %v", err)
	}
	if stderr != "" {
		t.Errorf("empty stderr = %q", stderr)
	}
	if !strings.Contains(stdout, "No completed runs to show.") {
		t.Errorf("empty stdout = %q", stdout)
	}

	badDir := filepath.Join(root, "results", "bad-model", "2026-12-16_12-00-00Z")
	if err := os.MkdirAll(badDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(badDir, "run.json"), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, err = captureExecute(t, []string{"results", "leaderboard", "--root", root})
	if err != nil {
		t.Fatalf("warning leaderboard error = %v", err)
	}
	if !strings.Contains(stderr, "warning:") || !strings.Contains(stderr, "bad-model") {
		t.Errorf("stderr = %q, want corrupt-run warning", stderr)
	}
	if !strings.Contains(stdout, "No completed runs to show.") {
		t.Errorf("stdout = %q", stdout)
	}
}

func TestExecuteResultsLeaderboardResultsRoot(t *testing.T) {
	root := leaderboardWorkspace(t)
	alt := filepath.Join(root, "alt-results", "model-a", "2026-12-16_12-00-00Z")
	if err := os.MkdirAll(alt, 0o700); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(cliLeaderboardRecord("model-a", 90))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(alt, "run.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	stdout, _, err := captureExecute(t, []string{"results", "leaderboard", "--root", root, "--results-root", "alt-results", "--json"})
	if err != nil {
		t.Fatalf("results-root leaderboard error = %v", err)
	}
	var leaderboard results.Leaderboard
	if err := json.Unmarshal([]byte(stdout), &leaderboard); err != nil {
		t.Fatalf("decode JSON output: %v", err)
	}
	if len(leaderboard.Cohorts) != 1 || len(leaderboard.Cohorts[0].Entries) != 1 {
		t.Fatalf("leaderboard = %+v", leaderboard)
	}
	if leaderboard.Cohorts[0].Entries[0].MeanOverallScore != 90 {
		t.Errorf("score = %v, want 90", leaderboard.Cohorts[0].Entries[0].MeanOverallScore)
	}
}
