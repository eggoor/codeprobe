package results

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eggoor/codeprobe/internal/measurement"
	"github.com/eggoor/codeprobe/internal/scoring"
)

func leaderboardRecord(model, stackID, hash string, overall float64) ComparableRun {
	settings := Settings{TaskSetSHA256: hash}
	if stackID != "" {
		settings.Stack = &StackRecord{ID: stackID, DisplayName: stackID}
	}
	record := RunRecord{
		SchemaVersion:  SchemaVersion,
		Status:         StatusCompleted,
		ModelName:      model,
		StartedAtUTC:   "2026-12-16T12:00:00Z",
		EndedAtUTC:     "2026-12-16T12:10:00Z",
		BenchmarkWallS: 10,
		Settings:       settings,
		Scores: &scoring.Scores{
			OverallScore:         overall,
			PassAt1:              overall / 100,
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
		Derived: Derived{TasksAttempted: 10},
	}
	return ComparableRun{Path: model + "/2026-12-16_12-00-00Z", Run: record}
}

func TestBuildLeaderboardStatisticsForThreeRuns(t *testing.T) {
	first := leaderboardRecord("alpha", "go", "abcdef1234567890", 70)
	first.Run.StartedAtUTC = "2026-12-14T12:00:00Z"
	first.Run.Scores.PassAt1 = 0.5
	first.Run.Scores.TieBreak.HardTaskScore = 50
	first.Run.Scores.MetadataCompleteness = 80
	first.Run.Scores.RunQuality = 90
	first.Run.BenchmarkWallS = 10
	first.Run.Throughput.GenerationTokensPerS = 100
	first.Run.Timing.TTFTMS = measurement.Distribution{Count: 1, Mean: 120}
	first.Run.Scores.Confidence = "low"
	first.Run.Scores.Provisional = false
	first.Path = "alpha/2026-12-14_12-00-00Z"

	second := leaderboardRecord("alpha", "go", "abcdef1234567890", 80)
	second.Run.StartedAtUTC = "2026-12-15T12:00:00Z"
	second.Run.Scores.PassAt1 = 0.75
	second.Run.Scores.TieBreak.HardTaskScore = 60
	second.Run.Scores.MetadataCompleteness = 85
	second.Run.Scores.RunQuality = 80
	second.Run.BenchmarkWallS = 20
	second.Run.Throughput.GenerationTokensPerS = 0
	second.Run.Timing.TTFTMS = measurement.Distribution{Count: 0}
	second.Run.Scores.Confidence = "medium"
	second.Run.Scores.Provisional = true
	second.Path = "alpha/2026-12-15_12-00-00Z"

	third := leaderboardRecord("alpha", "go", "abcdef1234567890", 90)
	third.Run.StartedAtUTC = "2026-12-16T12:00:00Z"
	third.Run.Scores.PassAt1 = 1.0
	third.Run.Scores.TieBreak.HardTaskScore = 70
	third.Run.Scores.MetadataCompleteness = 90
	third.Run.Scores.RunQuality = 70
	third.Run.BenchmarkWallS = 30
	third.Run.Throughput.GenerationTokensPerS = 200
	third.Run.Timing.TTFTMS = measurement.Distribution{Count: 2, Mean: 240}
	third.Run.Scores.Confidence = "high"
	third.Path = "alpha/2026-12-16_12-00-00Z"

	// Pass runs in non-chronological order to exercise latest-run selection.
	leaderboard := BuildLeaderboard([]ComparableRun{third, first, second}, LeaderboardFilter{})
	if len(leaderboard.Cohorts) != 1 {
		t.Fatalf("cohorts = %d, want 1", len(leaderboard.Cohorts))
	}
	cohort := leaderboard.Cohorts[0]
	if cohort.Stack != "go" || cohort.TaskSetSHA256 != "abcdef1234567890" || cohort.TasksTotal != 10 {
		t.Fatalf("unexpected cohort = %+v", cohort)
	}
	if len(cohort.Entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(cohort.Entries))
	}
	entry := cohort.Entries[0]
	if entry.Rank != 1 || entry.ModelName != "alpha" || entry.Runs != 3 {
		t.Errorf("identity = rank %d model %q runs %d", entry.Rank, entry.ModelName, entry.Runs)
	}
	if entry.MeanOverallScore != 80 || entry.MinOverallScore != 70 || entry.MaxOverallScore != 90 {
		t.Errorf("overall mean/min/max = %v/%v/%v", entry.MeanOverallScore, entry.MinOverallScore, entry.MaxOverallScore)
	}
	if entry.StdDevOverallScore == nil || math.Abs(*entry.StdDevOverallScore-10) > 1e-9 {
		t.Errorf("stddev = %v, want 10", entry.StdDevOverallScore)
	}
	if entry.MeanPassAt1 != 0.75 {
		t.Errorf("mean pass@1 = %v, want 0.75", entry.MeanPassAt1)
	}
	if entry.MeanHardTaskScore != 60 || entry.MeanMetadataCompleteness != 85 || entry.MeanRunQuality != 80 {
		t.Errorf("hard/metadata/quality = %v/%v/%v", entry.MeanHardTaskScore, entry.MeanMetadataCompleteness, entry.MeanRunQuality)
	}
	if entry.MeanBenchmarkWallS != 20 {
		t.Errorf("mean wall = %v, want 20", entry.MeanBenchmarkWallS)
	}
	if entry.MeanGenerationTokensPerS == nil || *entry.MeanGenerationTokensPerS != 150 {
		t.Errorf("mean generation tokens/s = %v, want 150", entry.MeanGenerationTokensPerS)
	}
	if entry.MeanTTFTMS == nil || *entry.MeanTTFTMS != 180 {
		t.Errorf("mean TTFT = %v, want 180", entry.MeanTTFTMS)
	}
	if entry.LowestConfidence != "low" || !entry.Provisional {
		t.Errorf("confidence/provisional = %q/%v", entry.LowestConfidence, entry.Provisional)
	}
	if entry.LatestRun != "alpha/2026-12-16_12-00-00Z" {
		t.Errorf("latest run = %q", entry.LatestRun)
	}
}

func TestBuildLeaderboardGroupingAndMissingMetadata(t *testing.T) {
	runs := []ComparableRun{
		leaderboardRecord("shared-a", "go", "hash-one-000000000", 80),
		leaderboardRecord("shared-b", "go", "hash-one-000000000", 70),
		leaderboardRecord("other-stack", "rust", "hash-one-000000000", 60),
		leaderboardRecord("other-hash", "go", "hash-two-000000000", 50),
		leaderboardRecord("missing", "", "", 40),
	}
	leaderboard := BuildLeaderboard(runs, LeaderboardFilter{})
	if len(leaderboard.Cohorts) != 4 {
		t.Fatalf("cohorts = %d, want 4", len(leaderboard.Cohorts))
	}
	if len(leaderboard.Cohorts[0].Entries) != 2 || leaderboard.Cohorts[0].Stack != "go" || leaderboard.Cohorts[0].TaskSetSHA256 != "hash-one-000000000" {
		t.Fatalf("first cohort = %+v", leaderboard.Cohorts[0])
	}
	var foundUnknown, foundUnrecorded bool
	for _, cohort := range leaderboard.Cohorts {
		if cohort.Stack == "unknown" && cohort.TaskSetSHA256 == "unrecorded" {
			foundUnknown = true
			foundUnrecorded = true
		}
	}
	if !foundUnknown || !foundUnrecorded {
		t.Fatalf("missing metadata cohort not found: %+v", leaderboard.Cohorts)
	}

	filtered := BuildLeaderboard(runs, LeaderboardFilter{Stack: "rust"})
	if len(filtered.Cohorts) != 1 || filtered.Cohorts[0].Stack != "rust" {
		t.Fatalf("filtered cohorts = %+v", filtered.Cohorts)
	}
	if len(filtered.Excluded) != 0 {
		t.Errorf("filter should not count excluded runs: %v", filtered.Excluded)
	}
}

func TestBuildLeaderboardExcludesIncompleteRuns(t *testing.T) {
	failed := leaderboardRecord("broken", "go", "hash", 0)
	failed.Run.Status = StatusFailed
	running := leaderboardRecord("running", "go", "hash", 0)
	running.Run.Status = StatusRunning
	missing := leaderboardRecord("missing", "go", "hash", 0)
	missing.Run.Scores = nil
	valid := leaderboardRecord("valid", "go", "hash", 75)

	leaderboard := BuildLeaderboard([]ComparableRun{failed, running, missing, valid}, LeaderboardFilter{})
	if leaderboard.Excluded[StatusFailed] != 1 || leaderboard.Excluded[StatusRunning] != 1 || leaderboard.Excluded["missing_scores"] != 1 {
		t.Errorf("excluded = %v", leaderboard.Excluded)
	}
	if len(leaderboard.Cohorts) != 1 || len(leaderboard.Cohorts[0].Entries) != 1 || leaderboard.Cohorts[0].Entries[0].ModelName != "valid" {
		t.Errorf("cohorts = %+v", leaderboard.Cohorts)
	}
}

func TestBuildLeaderboardNilSpeedAndSingleRunDeviation(t *testing.T) {
	run := leaderboardRecord("solo", "go", "hash", 70)
	run.Run.Throughput.GenerationTokensPerS = 0
	run.Run.Timing.TTFTMS = measurement.Distribution{}
	leaderboard := BuildLeaderboard([]ComparableRun{run}, LeaderboardFilter{})
	entry := leaderboard.Cohorts[0].Entries[0]
	if entry.StdDevOverallScore != nil {
		t.Errorf("single run stddev = %v, want nil", *entry.StdDevOverallScore)
	}
	if entry.MeanGenerationTokensPerS != nil || entry.MeanTTFTMS != nil {
		t.Errorf("unmeasured speed values = %v/%v, want nil", entry.MeanGenerationTokensPerS, entry.MeanTTFTMS)
	}
	rendered := RenderLeaderboard(leaderboard)
	if !strings.Contains(rendered, "70.00 ± n/a") {
		t.Errorf("rendered single run missing n/a deviation:\n%s", rendered)
	}
	if !strings.Contains(rendered, "| n/a | n/a |") {
		t.Errorf("rendered single run missing n/a speed cells:\n%s", rendered)
	}
}

func TestBuildLeaderboardTieBreakers(t *testing.T) {
	entry := func(name string, overall, hard, metadata, wall float64) ComparableRun {
		run := leaderboardRecord(name, "go", "hash", overall)
		run.Run.Scores.TieBreak.HardTaskScore = hard
		run.Run.Scores.MetadataCompleteness = metadata
		run.Run.Scores.TieBreak.MetadataCompleteness = metadata
		run.Run.BenchmarkWallS = wall
		return run
	}
	cases := []struct {
		name string
		runs []ComparableRun
		want []string
	}{
		{
			name: "hard task score",
			runs: []ComparableRun{
				entry("low", 80, 50, 90, 10),
				entry("high", 80, 70, 80, 20),
			},
			want: []string{"high", "low"},
		},
		{
			name: "metadata completeness",
			runs: []ComparableRun{
				entry("low", 80, 60, 70, 10),
				entry("high", 80, 60, 90, 20),
			},
			want: []string{"high", "low"},
		},
		{
			name: "lower benchmark wall",
			runs: []ComparableRun{
				entry("slow", 80, 60, 80, 30),
				entry("fast", 80, 60, 80, 10),
			},
			want: []string{"fast", "slow"},
		},
		{
			name: "model name",
			runs: []ComparableRun{
				entry("bravo", 80, 60, 80, 10),
				entry("alpha", 80, 60, 80, 10),
			},
			want: []string{"alpha", "bravo"},
		},
		{
			name: "overall scores equal after rounding",
			runs: []ComparableRun{
				entry("low", 80.001, 50, 80, 10),
				entry("high", 80.004, 70, 80, 10),
			},
			want: []string{"high", "low"},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			leaderboard := BuildLeaderboard(testCase.runs, LeaderboardFilter{})
			entries := leaderboard.Cohorts[0].Entries
			if len(entries) != len(testCase.want) {
				t.Fatalf("entries = %d, want %d", len(entries), len(testCase.want))
			}
			for index, entry := range entries {
				if entry.ModelName != testCase.want[index] {
					t.Errorf("position %d = %q, want %q", index, entry.ModelName, testCase.want[index])
				}
				if entry.Rank != index+1 {
					t.Errorf("position %d rank = %d, want %d", index, entry.Rank, index+1)
				}
			}
		})
	}
}

func TestRenderLeaderboard(t *testing.T) {
	first := leaderboardRecord("pipe|model", "go", "abcdef1234567890abcdef", 80)
	first.Run.BenchmarkWallS = 12.5
	first.Run.Scores.Provisional = true
	first.Run.Scores.Confidence = "low"
	duplicate := leaderboardRecord("pipe|model", "go", "abcdef1234567890abcdef", 80)
	duplicate.Run.StartedAtUTC = "2026-12-15T12:00:00Z"
	duplicate.Run.BenchmarkWallS = 12.5
	duplicate.Run.Scores.Provisional = true
	duplicate.Path = "pipe|model/2026-12-15_12-00-00Z"
	second := leaderboardRecord("beta", "go", "abcdef1234567890abcdef", 80)
	second.Run.StartedAtUTC = "2026-12-17T12:00:00Z"
	second.Run.BenchmarkWallS = 12.5
	rendered := RenderLeaderboard(BuildLeaderboard([]ComparableRun{first, duplicate, second}, LeaderboardFilter{}))
	if !strings.Contains(rendered, "Stack `go`") || !strings.Contains(rendered, "`abcdef123456`") {
		t.Errorf("rendered heading missing stack or short hash:\n%s", rendered)
	}
	if strings.Contains(rendered, "abcdef1234567890") {
		t.Errorf("rendered hash was not truncated:\n%s", rendered)
	}
	if !strings.Contains(rendered, `pipe\|model\*`) {
		t.Errorf("rendered model not escaped or marked provisional:\n%s", rendered)
	}
	if !strings.Contains(rendered, "Provisional") {
		t.Errorf("rendered output missing provisional footnote:\n%s", rendered)
	}
	if !strings.Contains(rendered, "± 0.00") {
		t.Errorf("rendered output missing deviation:\n%s", rendered)
	}
	if !strings.Contains(rendered, "hardware") || !strings.Contains(rendered, "never affect the rank") {
		t.Errorf("rendered output missing hardware note:\n%s", rendered)
	}
	empty := RenderLeaderboard(BuildLeaderboard(nil, LeaderboardFilter{}))
	if !strings.Contains(empty, "No completed runs to show.") {
		t.Errorf("empty leaderboard = %q", empty)
	}
}

func TestRenderLeaderboardExcludedRuns(t *testing.T) {
	// (a) no cohort and Excluded {"running":1,"failed":2,"missing_scores":1}
	// gives exactly "# Leaderboard\n\nNo completed runs to show.\n\nExcluded runs: failed 2, missing_scores 1, running 1.\n"
	leaderboard := Leaderboard{
		Cohorts:  []LeaderboardCohort{},
		Excluded: map[string]int{"running": 1, "failed": 2, "missing_scores": 1},
	}
	rendered := RenderLeaderboard(leaderboard)
	expected := "# Leaderboard\n\nNo completed runs to show.\n\nExcluded runs: failed 2, missing_scores 1, running 1.\n"
	if rendered != expected {
		t.Errorf("case (a) rendered = %q, want %q", rendered, expected)
	}

	// (b) one cohort and Excluded {"failed":1}: the line appears, and its index
	// in the output is greater than the index of the table row of the model.
	leaderboard2 := Leaderboard{
		Cohorts: []LeaderboardCohort{{
			Stack:         "go",
			TaskSetSHA256: "abcdef1234567890abcdef",
			TasksTotal:    10,
			Entries: []LeaderboardEntry{{
				Rank:      1,
				ModelName: "alpha",
				Runs:      1,
			}},
		}},
		Excluded: map[string]int{"failed": 1},
	}
	rendered2 := RenderLeaderboard(leaderboard2)
	// find index of "Excluded runs" line
	excludedIdx := strings.Index(rendered2, "Excluded runs")
	tableIdx := strings.Index(rendered2, "| 1 | alpha")
	if excludedIdx <= tableIdx {
		t.Errorf("case (b) excluded runs index %d should be greater than table row index %d", excludedIdx, tableIdx)
	}
	if !strings.Contains(rendered2, "Excluded runs: failed 1.\n\nGeneration tokens/s") {
		t.Errorf("case (b) missing blank line after the excluded runs line:\n%s", rendered2)
	}

	// (c) nothing excluded: the text "Excluded runs" does not appear.
	leaderboard3 := Leaderboard{
		Cohorts: []LeaderboardCohort{{
			Stack:         "go",
			TaskSetSHA256: "abcdef1234567890abcdef",
			TasksTotal:    10,
			Entries: []LeaderboardEntry{{
				Rank:      1,
				ModelName: "alpha",
				Runs:      1,
			}},
		}},
		Excluded: map[string]int{},
	}
	rendered3 := RenderLeaderboard(leaderboard3)
	if strings.Contains(rendered3, "Excluded runs") {
		t.Errorf("case (c) rendered should not contain 'Excluded runs', got %q", rendered3)
	}
}

func TestLoadAllRunsWarningsAndIgnoredEntries(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("ignored"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".gitkeep"), 0o700); err != nil {
		t.Fatal(err)
	}
	validRunDir := filepath.Join(root, "good-model", "2026-12-16_12-00-00Z")
	if err := os.MkdirAll(validRunDir, 0o700); err != nil {
		t.Fatal(err)
	}
	valid := leaderboardRecord("good-model", "go", "hash", 80)
	data, err := json.Marshal(valid.Run)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(validRunDir, "run.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}

	badRunDir := filepath.Join(root, "bad-model", "2026-12-16_12-00-00Z")
	if err := os.MkdirAll(badRunDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(badRunDir, "run.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "loose-model"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "loose-model", "README.md"), []byte("loose"), 0o600); err != nil {
		t.Fatal(err)
	}

	runs, warnings, err := LoadAllRuns(root)
	if err != nil {
		t.Fatalf("LoadAllRuns() error = %v", err)
	}
	if len(runs) != 1 || runs[0].Path != filepath.Join("good-model", "2026-12-16_12-00-00Z") {
		t.Errorf("runs = %+v", runs)
	}
	if len(warnings) != 2 {
		t.Fatalf("warnings = %v, want 2", warnings)
	}
	joined := strings.Join(warnings, "\n")
	if !strings.Contains(joined, "bad-model") || !strings.Contains(joined, "loose-model") {
		t.Errorf("warnings missing paths:\n%s", joined)
	}

	emptyRoot := t.TempDir()
	runs, warnings, err = LoadAllRuns(emptyRoot)
	if err != nil || len(runs) != 0 || len(warnings) != 0 {
		t.Errorf("empty LoadAllRuns() = %v, %v, %v", runs, warnings, err)
	}
}
