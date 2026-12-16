package metadata

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"runtime"
	"time"
)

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
