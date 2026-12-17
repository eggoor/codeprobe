package scoring

import (
	"testing"
	"time"

	"github.com/eggoor/codeprobe/internal/task"
)

func passingTask() task.Task {
	zero := 0
	return task.Task{
		ID:             "task-001-demo",
		Title:          "Demo",
		Difficulty:     task.DifficultyEasy,
		Language:       "csharp",
		TimeoutSeconds: 60,
		Runs: []task.RunSpec{{
			Name:    "run",
			Command: "dotnet run",
			Checks: []task.Check{
				{Name: "exit", Type: task.CheckExitCode, ExitCode: &zero},
				{Name: "output", Type: task.CheckStdoutEquals, Value: "ok"},
			},
		}},
	}
}

func passingAttempt() AttemptOutcome {
	zero := 0
	checkPass := CheckOutcome{Name: "exit", Type: task.CheckExitCode, Passed: true}
	outputPass := CheckOutcome{Name: "output", Type: task.CheckStdoutEquals, Passed: true}
	return AttemptOutcome{
		BuildSucceeded: true,
		Runs: []RunOutcome{{
			Name:     "run",
			ExitCode: zero,
			Checks:   []CheckOutcome{checkPass, outputPass},
		}},
		SourceFiles: 1,
		Duration:    5 * time.Second,
		Failure:     FailureNone,
	}
}

func assertQualityDetailMatchesScore(t *testing.T, score TaskScore) {
	t.Helper()
	var sum float64
	for _, value := range score.QualityDetail {
		sum += value
	}
	if round2(sum) != score.Components.Quality {
		t.Errorf("quality detail sum = %v, want %v (detail %+v)", round2(sum), score.Components.Quality, score.QualityDetail)
	}
}

func TestScoreTaskPerfect(t *testing.T) {
	score := ScoreTask(TaskOutcome{Task: passingTask(), Attempts: []AttemptOutcome{passingAttempt()}})
	if !score.Passed {
		t.Fatalf("Passed = false, want true (failure %s)", score.Failure)
	}
	if score.Score != 100 {
		t.Fatalf("Score = %v, want 100; components %+v", score.Score, score.Components)
	}
	if score.Components.Acceptance != 70 {
		t.Errorf("acceptance = %v, want 70", score.Components.Acceptance)
	}
	assertQualityDetailMatchesScore(t, score)
}

func TestScoreTaskNoSubmissionScoresZero(t *testing.T) {
	attempt := AttemptOutcome{Failure: FailureRefusal}
	score := ScoreTask(TaskOutcome{Task: passingTask(), Attempts: []AttemptOutcome{attempt}})
	if score.Score != 0 {
		t.Errorf("Score = %v, want 0", score.Score)
	}
	if score.Components != (Components{}) {
		t.Errorf("components = %+v, want all zero", score.Components)
	}
	if score.ContractDetail != (ContractDetail{}) {
		t.Errorf("contract detail = %+v, want all zero", score.ContractDetail)
	}
	if score.Failure != FailureRefusal {
		t.Errorf("Failure = %q, want %q", score.Failure, FailureRefusal)
	}
	if score.QualityDetail["base"] != 0 {
		t.Errorf("quality base = %v, want 0", score.QualityDetail["base"])
	}
	assertQualityDetailMatchesScore(t, score)
}

func TestScoreTaskPolicyViolatingSubmissionScoresZero(t *testing.T) {
	attempt := passingAttempt()
	attempt.BuildSucceeded = false
	attempt.PolicyViolated = true
	attempt.Failure = FailureBuildError
	attempt.Runs = nil
	score := ScoreTask(TaskOutcome{Task: passingTask(), Attempts: []AttemptOutcome{attempt}})
	if score.Score != 0 {
		t.Errorf("Score = %v, want 0", score.Score)
	}
	if score.Components != (Components{}) {
		t.Errorf("components = %+v, want all zero", score.Components)
	}
	if score.ContractDetail.SourcePolicy != 0 {
		t.Errorf("source policy = %v, want 0", score.ContractDetail.SourcePolicy)
	}
	if score.Components.Quality != 0 || score.QualityDetail["base"] != 0 {
		t.Errorf("quality = %v (base %v), want 0", score.Components.Quality, score.QualityDetail["base"])
	}
	if score.Failure != FailureBuildError {
		t.Errorf("Failure = %q, want %q", score.Failure, FailureBuildError)
	}
	assertQualityDetailMatchesScore(t, score)
}

func TestScoreTaskBuildFailureWithFilesScoresSourcePolicyOnly(t *testing.T) {
	attempt := passingAttempt()
	attempt.BuildSucceeded = false
	attempt.Failure = FailureBuildError
	attempt.Runs = nil
	score := ScoreTask(TaskOutcome{Task: passingTask(), Attempts: []AttemptOutcome{attempt}})
	if score.Score != 2 {
		t.Errorf("Score = %v, want 2", score.Score)
	}
	if score.Components.Contract != 2 {
		t.Errorf("contract = %v, want 2", score.Components.Contract)
	}
	if score.Components.Acceptance != 0 || score.Components.Efficiency != 0 {
		t.Errorf("acceptance = %v, efficiency = %v, want 0", score.Components.Acceptance, score.Components.Efficiency)
	}
	if score.Components.Quality != 0 || score.QualityDetail["base"] != 0 {
		t.Errorf("quality = %v (base %v), want 0", score.Components.Quality, score.QualityDetail["base"])
	}
	assertQualityDetailMatchesScore(t, score)
}

func TestScoreTaskBuildTimeoutWithFilesLosesQuality(t *testing.T) {
	attempt := passingAttempt()
	attempt.BuildSucceeded = false
	attempt.TimedOut = true
	attempt.Failure = FailureTimeout
	attempt.Runs = nil
	score := ScoreTask(TaskOutcome{Task: passingTask(), Attempts: []AttemptOutcome{attempt}})
	if score.Components.Quality != 0 || score.QualityDetail["base"] != 0 {
		t.Errorf("quality = %v (base %v), want 0", score.Components.Quality, score.QualityDetail["base"])
	}
	if score.Components.Contract != 2 {
		t.Errorf("contract = %v, want 2", score.Components.Contract)
	}
	if score.Failure != FailureTimeout {
		t.Errorf("Failure = %q, want %q", score.Failure, FailureTimeout)
	}
	assertQualityDetailMatchesScore(t, score)
}

func TestScoreTaskFailureCapped(t *testing.T) {
	attempt := passingAttempt()
	attempt.Runs[0].Checks[1].Passed = false
	score := ScoreTask(TaskOutcome{Task: passingTask(), Attempts: []AttemptOutcome{attempt}})
	if score.Passed {
		t.Fatal("Passed = true, want false")
	}
	if score.Score > 69 {
		t.Fatalf("Score = %v, want <= 69", score.Score)
	}
	if score.Failure != FailureWrongOutput {
		t.Errorf("Failure = %q, want %q", score.Failure, FailureWrongOutput)
	}
}

func TestScoreTaskFailedStdoutExactLosesContractOutputCredit(t *testing.T) {
	spec := passingTask()
	spec.Runs[0].Checks = []task.Check{{
		Name:  "exact-output",
		Type:  task.CheckStdoutExact,
		Value: "expected\n",
	}}
	attempt := passingAttempt()
	attempt.Runs[0].Checks = []CheckOutcome{{
		Name:   "exact-output",
		Type:   task.CheckStdoutExact,
		Passed: false,
	}}
	score := ScoreTask(TaskOutcome{Task: spec, Attempts: []AttemptOutcome{attempt}})
	if score.Passed {
		t.Fatal("Passed = true, want false")
	}
	if score.ContractDetail.Output != 0 {
		t.Errorf("contract output = %v, want 0 for a failed stdout_exact check", score.ContractDetail.Output)
	}
}

func TestScoreTaskBuildFailure(t *testing.T) {
	attempt := passingAttempt()
	attempt.BuildSucceeded = false
	attempt.Failure = FailureBuildError
	attempt.Runs[0].Checks = nil
	score := ScoreTask(TaskOutcome{Task: passingTask(), Attempts: []AttemptOutcome{attempt}})
	if score.Passed {
		t.Fatal("Passed = true, want false")
	}
	if score.Components.Contract != 2 {
		t.Errorf("contract = %v, want 2 (source policy only)", score.Components.Contract)
	}
	if score.Failure != FailureBuildError {
		t.Errorf("Failure = %q, want build_error", score.Failure)
	}
}

func TestScoreTaskEarlyFailureGetsNoEfficiencyCredit(t *testing.T) {
	attempt := AttemptOutcome{
		Failure:  FailureInvalidResponse,
		Duration: 100 * time.Millisecond,
	}
	score := ScoreTask(TaskOutcome{Task: passingTask(), Attempts: []AttemptOutcome{attempt}})
	if score.Passed {
		t.Fatal("Passed = true, want false")
	}
	if score.Components.Efficiency != 0 {
		t.Errorf("efficiency = %v, want 0 when no build or run happened", score.Components.Efficiency)
	}
	if score.EfficiencyDetail.Ratio != 0 {
		t.Errorf("efficiency ratio = %v, want 0", score.EfficiencyDetail.Ratio)
	}
	if score.Score > 69 {
		t.Errorf("score = %v, want capped at or below 69", score.Score)
	}
}

func TestScoreTaskEfficiencyUsesMedianAttemptDuration(t *testing.T) {
	fast := passingAttempt()
	fast.BuildDuration = 1 * time.Second
	fast.Runs[0].Duration = 1 * time.Second

	slow := passingAttempt()
	slow.BuildDuration = 10 * time.Second
	slow.Runs[0].Duration = 10 * time.Second

	// Limit is 60s. Median of 2s, 20s, 20s is 20s => ratio 0.333 => 7 points.
	score := ScoreTask(TaskOutcome{
		Task:     passingTask(),
		Attempts: []AttemptOutcome{fast, slow, slow},
	})
	if score.Components.Efficiency != 7 {
		t.Errorf("efficiency = %v, want 7 (ratio %v)", score.Components.Efficiency, score.EfficiencyDetail.Ratio)
	}
	if score.EfficiencyDetail.MeasuredS != 20 {
		t.Errorf("measured_s = %v, want 20 (median)", score.EfficiencyDetail.MeasuredS)
	}
}

func TestAggregateScoresUsesDifficultyWeights(t *testing.T) {
	scores := []TaskScore{
		{TaskID: "easy", Difficulty: task.DifficultyTrivial, Weight: 1, Score: 100, Passed: true, Failure: FailureNone},
		{TaskID: "hard", Difficulty: task.DifficultyMedium, Weight: 4, Score: 50, Passed: false, Failure: FailureWrongOutput},
	}
	tasks := []task.Task{
		{ID: "easy", Difficulty: task.DifficultyTrivial},
		{ID: "hard", Difficulty: task.DifficultyMedium},
	}
	aggregate := AggregateScores(scores, tasks, map[string]bool{"easy": true, "hard": false})
	if aggregate.TestScore != (100*1+50*4)/5.0 {
		t.Fatalf("TestScore = %v", aggregate.TestScore)
	}
	if aggregate.PassAt1 != 0.5 {
		t.Errorf("PassAt1 = %v, want 0.5", aggregate.PassAt1)
	}
	if aggregate.FailureTaxonomy[FailureWrongOutput] != 1 {
		t.Errorf("failure taxonomy = %+v", aggregate.FailureTaxonomy)
	}
}

func TestAggregateScoresCountsUnattemptedAsZero(t *testing.T) {
	scores := []TaskScore{{TaskID: "a", Difficulty: task.DifficultyEasy, Weight: 2, Score: 100, Passed: true, Failure: FailureNone}}
	tasks := []task.Task{
		{ID: "a", Difficulty: task.DifficultyEasy},
		{ID: "b", Difficulty: task.DifficultyMedium},
	}
	aggregate := AggregateScores(scores, tasks, map[string]bool{"a": true})
	if aggregate.PassAt1 != 0.5 {
		t.Errorf("PassAt1 = %v, want 0.5", aggregate.PassAt1)
	}
	want := round2((100 * 2.0) / 6.0)
	if aggregate.TestScore != want {
		t.Errorf("TestScore = %v, want %v (unattempted task weight counts as zero)", aggregate.TestScore, want)
	}
}

func TestRunQualityAppliesHalfCreditForDocumentedGap(t *testing.T) {
	report := RunQuality([]QualityItem{
		{Area: "timing", Name: "present", Points: 10, Status: QualityPresent},
		{Area: "timing", Name: "unavailable", Points: 10, Status: QualityUnavailable, Reason: "not exposed"},
		{Area: "timing", Name: "unavailable-no-reason", Points: 10, Status: QualityUnavailable},
		{Area: "timing", Name: "missing", Points: 10, Status: QualityMissing},
	})
	if report.EarnedPoints != 15 {
		t.Fatalf("earned = %v, want 15", report.EarnedPoints)
	}
	if report.Score != 37.5 {
		t.Fatalf("score = %v, want 37.5", report.Score)
	}
}

func TestFinalizeScoresConfidenceAndProvisional(t *testing.T) {
	aggregate := Aggregate{
		TotalTasks:   1,
		TasksPassed:  1,
		PassAt1:      1,
		PassAtK:      1,
		TestScore:    90,
		ByDifficulty: map[string]DifficultyAggregate{},
	}
	scores := []TaskScore{{
		TaskID: "a", Difficulty: task.DifficultyHard, Weight: 8, Score: 90, Passed: true,
	}}
	result := FinalizeScores(aggregate, 95, 95, time.Minute, scores)
	if result.Confidence != "high" {
		t.Errorf("confidence = %q, want high", result.Confidence)
	}
	if result.Provisional {
		t.Error("provisional = true, want false")
	}
	if result.TieBreak.HardTaskScore != 90 {
		t.Errorf("hard task score = %v, want 90", result.TieBreak.HardTaskScore)
	}

	low := FinalizeScores(aggregate, 60, 60, time.Minute, scores)
	if low.Confidence != "low" || !low.Provisional {
		t.Errorf("low result = confidence %q provisional %t", low.Confidence, low.Provisional)
	}
}
