package results

import (
	"time"

	"github.com/eggoor/codeprobe/internal/measurement"
	"github.com/eggoor/codeprobe/internal/scoring"
)

// SchemaVersion is the run.json schema version.
const SchemaVersion = 1

// Run status values.
const (
	StatusRunning   = "running"
	StatusCompleted = "completed"
	StatusFailed    = "failed"
)

// RunRecord is the run.json document.
type RunRecord struct {
	SchemaVersion       int                     `json:"schema_version"`
	Status              string                  `json:"status"`
	Error               string                  `json:"error,omitempty"`
	ModelName           string                  `json:"model_name"`
	ModelDir            string                  `json:"model_dir"`
	StartedAtUTC        string                  `json:"started_at_utc"`
	EndedAtUTC          string                  `json:"ended_at_utc"`
	TotalWallS          float64                 `json:"total_wall_s"`
	MetadataCollectionS float64                 `json:"metadata_collection_s"`
	BenchmarkWallS      float64                 `json:"benchmark_wall_s"`
	ScoringWallS        float64                 `json:"scoring_wall_s"`
	Settings            Settings                `json:"settings"`
	Tokens              measurement.TokenTotals `json:"tokens"`
	Timing              measurement.Timing      `json:"timing"`
	Throughput          measurement.Throughput  `json:"throughput"`
	Resources           Resources               `json:"resources"`
	Reliability         measurement.Reliability `json:"reliability"`
	Derived             Derived                 `json:"derived"`
	Warmup              *Warmup                 `json:"warmup,omitempty"`
	Scores              *scoring.Scores         `json:"scores"`
	Artifacts           Artifacts               `json:"artifacts"`
	SkippedTasks        []string                `json:"skipped_tasks,omitempty"`
}

// StackRecord identifies the language stack used for a run.
type StackRecord struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name,omitempty"`
	Language    string `json:"language,omitempty"`
	Version     string `json:"version,omitempty"`
	Toolchain   string `json:"toolchain,omitempty"`
	Source      string `json:"source,omitempty"`
	Adapter     string `json:"adapter,omitempty"`
}

// Settings records the fixed evaluation profile and execution configuration.
type Settings struct {
	Attempts           int               `json:"attempts"`
	Seed               *int64            `json:"seed"`
	Streaming          bool              `json:"streaming"`
	MaxTokens          int               `json:"max_tokens"`
	Temperature        *float64          `json:"temperature"`
	TopP               *float64          `json:"top_p"`
	TopK               *int              `json:"top_k"`
	TargetFramework    string            `json:"target_framework"`
	Provider           string            `json:"provider"`
	ModelID            string            `json:"model_id"`
	BaseURL            string            `json:"base_url"`
	Backend            string            `json:"backend"`
	BackendDetails     map[string]string `json:"backend_details,omitempty"`
	DockerImage        string            `json:"docker_image,omitempty"`
	EvaluationProfile  string            `json:"evaluation_profile"`
	Warmup             bool              `json:"warmup"`
	SystemPromptSHA256 string            `json:"system_prompt_sha256,omitempty"`
	Stack              *StackRecord      `json:"stack,omitempty"`
	TaskSetSHA256      string            `json:"task_set_sha256,omitempty"`
}

// Resources records measured host/GPU resource use. Unknown values are null.
type Resources struct {
	PeakRAMBytes  *int64            `json:"peak_ram_bytes"`
	PeakVRAMBytes *int64            `json:"peak_vram_bytes"`
	AvgCPUPct     *float64          `json:"avg_cpu_pct"`
	AvgGPUPct     *float64          `json:"avg_gpu_pct"`
	PeakPowerW    *float64          `json:"peak_power_w"`
	EnergyJ       *float64          `json:"energy_j"`
	PeakTempC     *float64          `json:"peak_temp_c"`
	Throttled     *bool             `json:"throttled"`
	Notes         map[string]string `json:"notes,omitempty"`
}

// Derived contains aggregate benchmark statistics.
type Derived struct {
	TasksAttempted          int                `json:"tasks_attempted"`
	TasksPassed             int                `json:"tasks_passed"`
	PassRate                float64            `json:"pass_rate"`
	PassAt1                 float64            `json:"pass_at_1"`
	PassAtK                 float64            `json:"pass_at_k"`
	PassRateByDifficulty    map[string]float64 `json:"pass_rate_by_difficulty"`
	AverageTaskScore        float64            `json:"average_task_score"`
	MedianTaskScore         float64            `json:"median_task_score"`
	ScoreStdDev             float64            `json:"score_stddev"`
	CompileSuccessRate      float64            `json:"compile_success_rate"`
	RuntimeSuccessRate      float64            `json:"runtime_success_rate"`
	FailureTaxonomy         map[string]int     `json:"failure_taxonomy"`
	TokensPerPassedTask     *float64           `json:"tokens_per_passed_task"`
	WallTimePerPassedTask   *float64           `json:"wall_time_per_passed_task"`
	CostPerPassedTask       *float64           `json:"cost_per_passed_task"`
	ReasoningTokenRatio     *float64           `json:"reasoning_token_ratio"`
	CompletionTokenRatio    *float64           `json:"completion_token_ratio"`
	CacheHitRate            *float64           `json:"cache_hit_rate"`
	ScoreVariance           *float64           `json:"score_variance"`
	ThroughputByConcurrency map[string]float64 `json:"throughput_by_concurrency,omitempty"`
}

// Warmup records the untimed warm-up request.
type Warmup struct {
	Performed     bool                        `json:"performed"`
	StartedAtUTC  string                      `json:"started_at_utc,omitempty"`
	Metrics       *measurement.RequestMetrics `json:"metrics,omitempty"`
	ResponseBytes int                         `json:"response_bytes"`
	Error         string                      `json:"error,omitempty"`
}

// Artifacts lists result artifact paths relative to the run directory.
type Artifacts struct {
	TesteeEnvironment   string `json:"testee_environment"`
	TesteeModel         string `json:"testee_model"`
	TesteeServer        string `json:"testee_server"`
	ExaminerEnvironment string `json:"examiner_environment"`
	ExaminerModel       string `json:"examiner_model"`
	ExaminerServer      string `json:"examiner_server"`
	ExaminerStats       string `json:"examiner_stats"`
	MetadataScore       string `json:"metadata_score"`
	Tasks               string `json:"tasks"`
	Raw                 string `json:"raw"`
	Summary             string `json:"summary"`
}

// DefaultArtifacts returns the canonical artifact path map.
func DefaultArtifacts() Artifacts {
	return Artifacts{
		TesteeEnvironment:   "testee/environment.json",
		TesteeModel:         "testee/model.json",
		TesteeServer:        "testee/server.json",
		ExaminerEnvironment: "examiner/environment.json",
		ExaminerModel:       "examiner/model.json",
		ExaminerServer:      "examiner/server.json",
		ExaminerStats:       "examiner/stats.json",
		MetadataScore:       "metadata-score.json",
		Tasks:               "tasks/",
		Raw:                 "raw/",
		Summary:             "summary.md",
	}
}

// TaskTiming is written to tasks/<task>/timing.json.
type TaskTiming struct {
	TaskID             string                       `json:"task_id"`
	StartedAtUTC       string                       `json:"started_at_utc"`
	EndedAtUTC         string                       `json:"ended_at_utc"`
	TaskWallS          float64                      `json:"task_wall_s"`
	RequestWallMS      []float64                    `json:"request_wall_ms"`
	PromptTokens       int                          `json:"prompt_tokens"`
	CompletionTokens   int                          `json:"completion_tokens"`
	ReasoningTokens    int                          `json:"reasoning_tokens"`
	CachedPromptTokens int                          `json:"cached_prompt_tokens"`
	TotalTokens        int                          `json:"total_tokens"`
	TokenSource        string                       `json:"token_source"`
	Requests           []measurement.RequestMetrics `json:"requests"`
	Attempts           []AttemptTiming              `json:"attempts,omitempty"`
	BuildS             float64                      `json:"build_s"`
	RunS               float64                      `json:"run_s"`
	CompileSuccess     bool                         `json:"compile_success"`
	RuntimeSuccess     bool                         `json:"runtime_success"`
	ExitCode           *int                         `json:"exit_code"`
	StdoutBytes        int                          `json:"stdout_bytes"`
	StderrBytes        int                          `json:"stderr_bytes"`
	SourceFiles        int                          `json:"source_files"`
	SourceLines        int                          `json:"source_lines"`
	SourceBytes        int64                        `json:"source_bytes"`
	BuildWarnings      int                          `json:"build_warnings"`
	BuildErrors        int                          `json:"build_errors"`
	PeakMemoryBytes    *int64                       `json:"peak_memory_bytes"`
	PeakMemoryMethod   string                       `json:"peak_memory_method,omitempty"`
	Retries            int                          `json:"retries"`
	CostUSD            *float64                     `json:"cost_usd"`
}

// AttemptTiming records secondary attempts when attempts > 1.
type AttemptTiming struct {
	Attempt        int                          `json:"attempt"`
	TaskWallS      float64                      `json:"task_wall_s"`
	Requests       []measurement.RequestMetrics `json:"requests"`
	BuildS         float64                      `json:"build_s"`
	RunS           float64                      `json:"run_s"`
	CompileSuccess bool                         `json:"compile_success"`
	RuntimeSuccess bool                         `json:"runtime_success"`
	Passed         bool                         `json:"passed"`
	Score          float64                      `json:"score"`
}

// TaskSummary is a convenience record used while assembling run.json.
type TaskSummary struct {
	Timing TaskTiming
	Score  scoring.TaskScore
}

// ComparisonRun is one run in a comparison report.
type ComparisonRun struct {
	Path                 string  `json:"path"`
	ModelName            string  `json:"model_name"`
	StartedAtUTC         string  `json:"started_at_utc"`
	EndedAtUTC           string  `json:"ended_at_utc"`
	TestScore            float64 `json:"test_score"`
	MetadataCompleteness float64 `json:"metadata_completeness"`
	RunQuality           float64 `json:"run_quality"`
	Confidence           string  `json:"confidence"`
	PassedTasks          int     `json:"passed_tasks"`
	TotalTasks           int     `json:"total_tasks"`
	BenchmarkWallS       float64 `json:"benchmark_wall_s"`
	Status               string  `json:"status"`
}

// ValidationReport is the result of validating a run directory.
type ValidationReport struct {
	Path     string     `json:"path"`
	Valid    bool       `json:"valid"`
	Errors   []string   `json:"errors"`
	Warnings []string   `json:"warnings"`
	Run      *RunRecord `json:"run,omitempty"`
}

// RunTimestamp formats a timestamp for a run directory name.
func RunTimestamp(started time.Time) string {
	return formatRunDirectoryName(started.UTC(), false)
}
