package metadata

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"path"
	"runtime"
	"strings"
	"time"
)

// ExaminerServerInput configures metadata collection for the inference server
// that serves the examining agent. The harness has no implicit examiner
// endpoint; when BaseURL is empty the result records null fields with reasons.
type ExaminerServerInput struct {
	BaseURL       string
	APIKey        string
	Client        *http.Client
	TesteeBaseURL string
}

// CollectExaminerServer records metadata for the examiner's own inference
// server. It never copies testee-server metadata. Evidence is stored below
// raw/server/examiner/ so it cannot overwrite testee raw responses.
func CollectExaminerServer(ctx context.Context, input ExaminerServerInput) (ServerMetadata, map[string][]byte) {
	if strings.TrimSpace(input.BaseURL) == "" {
		return unavailableExaminerServer()
	}

	server, raw := CollectServer(ctx, ServerInput{
		BaseURL: input.BaseURL,
		APIKey:  input.APIKey,
		Client:  input.Client,
	})
	prefixed := make(map[string][]byte, len(raw))
	for name, data := range raw {
		prefixed[path.Join("examiner", name)] = data
	}
	server.Evidence = prefixExaminerServerPaths(server.Evidence)
	server.Observability.RawFiles = prefixExaminerServerPaths(server.Observability.RawFiles)

	testeeBase := strings.TrimSpace(input.TesteeBaseURL)
	switch {
	case testeeBase == "":
		server.Missing["shared.shared"] = "no testee endpoint was available for comparison"
		server.Shared.Note = "an examiner inference endpoint was configured, but no testee endpoint was available for comparison; sharing is unknown"
	default:
		if sameServerEndpoint(input.BaseURL, testeeBase) {
			server.Shared.Shared = boolPointer(true)
			server.Shared.Note = "examiner and testee inference requests use the same configured endpoint; concurrent examiner/testee load may interfere with timing measurements"
			server.Shared.Evidence = append(server.Shared.Evidence,
				"configured examiner base URL equals configured testee base URL")
			delete(server.Missing, "shared.shared")
		} else {
			server.Missing["shared.shared"] = "configured examiner and testee endpoints differ, but physical server sharing cannot be verified"
			server.Shared.Note = "the harness cannot observe concurrent clients through the OpenAI-compatible API; configured endpoints differ, but distinct physical servers are not guaranteed"
			server.Shared.Evidence = append(server.Shared.Evidence,
				"configured examiner base URL differs from configured testee base URL")
		}
	}
	return server, prefixed
}

func unavailableExaminerServer() (ServerMetadata, map[string][]byte) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	reason := "the examiner's inference server endpoint is not exposed to or configured for the harness; no HTTP probe was attempted"
	server := ServerMetadata{
		SchemaVersion:  1,
		CollectedAtUTC: now,
		API: ServerAPI{
			Endpoints: []string{},
		},
		Shared: ServerShared{
			Note: "the harness cannot observe the examiner agent's inference server; sharing with the testee inference server is unknown",
		},
		Missing:  make(map[string]string),
		Evidence: []string{"raw/server/examiner/status.txt"},
	}
	missingFields := []string{
		"software.product", "software.version", "software.commit", "software.image_digest", "software.package",
		"launch.command_line", "launch.flags", "launch.environment", "launch.config_path",
		"launch.config_sha256", "launch.working_directory", "launch.pid", "launch.start_time_utc",
		"launch.uptime_seconds",
		"api.base_url", "api.dialect", "api.model_alias", "api.auth_scheme", "api.request_timeout_s",
		"api.streaming",
		"backend.backend", "backend.devices", "backend.tensor_parallelism", "backend.pipeline_parallelism",
		"backend.gpu_offload_layers", "backend.compute_dtype", "backend.flash_attention",
		"backend.paged_attention", "backend.kv_cache_dtype", "backend.kv_cache_bytes",
		"scheduler.max_concurrent_requests", "scheduler.continuous_batching", "scheduler.batch_size",
		"scheduler.queue_depth", "scheduler.prefill_limit", "scheduler.decode_limit",
		"scheduler.prefix_caching", "scheduler.speculative_decoding", "scheduler.draft_model",
		"observability.health_url", "observability.health_ok", "observability.version_url",
		"observability.props_url", "observability.metrics_url", "observability.metrics_saved",
		"observability.logs_path", "observability.server_header", "observability.raw_files",
		"accounting.prompt_tokens_reported", "accounting.completion_tokens_reported",
		"accounting.reasoning_tokens_reported", "accounting.cached_tokens_reported",
		"accounting.server_timings_reported", "accounting.timing_units",
	}
	for _, field := range missingFields {
		server.Missing[field] = reason
	}
	server.Missing["shared.shared"] = "cannot determine whether the examiner and testee share an inference server: the examiner server endpoint is not exposed to the harness"
	server.Missing["shared.concurrent_clients"] = "concurrent client count for the examiner inference server is not observable from the harness"

	status := "# artifact: examiner/server.json\n" +
		"# collected_at_utc: " + now + "\n" +
		"# endpoint: null\n" +
		"# probe: no HTTP request was attempted because no examiner inference server endpoint is configured for the harness\n" +
		"# reason: " + reason + "\n" +
		"# shared: unknown; examiner and testee server sharing cannot be determined\n"
	raw := map[string][]byte{
		"examiner/status.txt": []byte(status),
	}
	return server, raw
}

func prefixExaminerServerPaths(values []string) []string {
	prefixed := make([]string, len(values))
	for index, value := range values {
		prefixed[index] = strings.Replace(value, "raw/server/", "raw/server/examiner/", 1)
	}
	return prefixed
}

func sameServerEndpoint(left, right string) bool {
	left = strings.TrimRight(strings.TrimSpace(left), "/")
	right = strings.TrimRight(strings.TrimSpace(right), "/")
	return left != "" && left == right
}

// ExaminerInput describes the running agent and harness.
type ExaminerInput struct {
	Harness        string
	HarnessVersion string
	SessionID      string
	Provider       string
	ModelID        string
	Version        string
	ContextWindow  int
	Sampling       map[string]any
	SystemPrompt   string
}

// CollectExaminerEnvironment captures the examiner host, including the fact
// that it may be the same host as the testee.
func CollectExaminerEnvironment(ctx context.Context, root, endpoint string) (Environment, map[string][]byte) {
	collector := NewCollector(root)
	environment, raw := collector.Environment(ctx, endpoint)
	environment.Conditions.Notes = append(environment.Conditions.Notes,
		"this is the examiner host; the testee may run on the same or a different host")
	if environment.Host.Hostname != nil {
		environment.Conditions.Notes = append(environment.Conditions.Notes,
			"testee and examiner environment blocks must be compared to determine whether inference shares this host")
	}
	return environment, raw
}

// CollectExaminerModel records the harness and, when available, the agent
// model. Unknown values stay null with a reason.
func CollectExaminerModel(input ExaminerInput, environment Environment) ExaminerModel {
	model := ExaminerModel{
		Harness:        input.Harness,
		HarnessVersion: input.HarnessVersion,
		Sampling:       input.Sampling,
		Notes:          []string{},
	}
	if model.Harness == "" {
		model.Harness = "unknown"
	}
	if model.HarnessVersion == "" {
		model.HarnessVersion = "unknown"
	}
	if input.Provider != "" {
		model.AgentProvider = stringPointer(input.Provider)
	}
	if input.ModelID != "" {
		model.ModelID = stringPointer(input.ModelID)
	}
	if input.Version != "" {
		model.Version = stringPointer(input.Version)
	}
	if input.ContextWindow > 0 {
		model.ContextWindow = intPointer(input.ContextWindow)
	}
	if input.SystemPrompt != "" {
		model.SystemPromptSHA256 = stringPointer(hashText(input.SystemPrompt))
	}
	if model.AgentProvider == nil {
		model.Notes = append(model.Notes, "agent provider is not exposed to the benchmark harness")
	}
	if model.ModelID == nil {
		model.Notes = append(model.Notes, "agent model ID is not exposed to the benchmark harness")
	}
	if model.ContextWindow == nil {
		model.Notes = append(model.Notes, "agent context window is not exposed to the benchmark harness")
	}
	if model.SystemPromptSHA256 == nil {
		model.Notes = append(model.Notes, "agent system prompt is not exposed to the benchmark harness")
	}
	model.Capabilities = map[string]any{
		"tool_calling": true,
		"streaming":    true,
	}
	if environment.OS.Architecture != nil {
		model.Capabilities["harness_architecture"] = *environment.OS.Architecture
	}
	return model
}

// NewExaminerStats creates a stats record at the start of the run.
func NewExaminerStats(input ExaminerInput, started time.Time) ExaminerStats {
	stats := ExaminerStats{
		Harness:        input.Harness,
		HarnessVersion: input.HarnessVersion,
		StartedAtUTC:   started.UTC().Format(time.RFC3339),
		Notes: []string{
			"statistics are collected by the CodeProbe harness; values that the harness cannot observe remain null",
			"examiner platform: " + runtime.GOOS + "/" + runtime.GOARCH,
			"agent turns, tool calls and shell commands are not exposed to the harness process and remain null",
			"files_written counts result artifacts written below the run directory",
		},
	}
	if input.SessionID != "" {
		stats.SessionID = stringPointer(input.SessionID)
	}
	if value := os.Getenv("OPENCODE_SESSION_ID"); value != "" && stats.SessionID == nil {
		stats.SessionID = stringPointer(value)
	}
	return stats
}

// FinishExaminerStats records final values that the harness can measure.
func FinishExaminerStats(stats *ExaminerStats, ended time.Time, testeeRequests int, promptTokens, completionTokens, reasoningTokens, cachedTokens int) {
	if stats == nil {
		return
	}
	if stats.StartedAtUTC != "" {
		if started, err := time.Parse(time.RFC3339, stats.StartedAtUTC); err == nil {
			wall := ended.Sub(started).Seconds()
			stats.TotalWallS = &wall
		}
	}
	stats.EndedAtUTC = stringPointer(ended.UTC().Format(time.RFC3339))
	stats.TesteeRequests = intPointer(testeeRequests)
	stats.PromptTokens = intPointer(promptTokens)
	stats.CompletionTokens = intPointer(completionTokens)
	stats.ReasoningTokens = intPointer(reasoningTokens)
	stats.CachedPromptTokens = intPointer(cachedTokens)
}

func hashText(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

// RedactString exposes the collector's secret redaction for report writers.
func RedactString(value string) string {
	return redactString(value)
}
