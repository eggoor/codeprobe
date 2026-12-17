package stack

import (
	"context"
	"strings"
)

// AdapterInfo identifies an adapter and the canonical stack it implements.
type AdapterInfo struct {
	ID      string   `json:"id"`
	Version string   `json:"version"`
	StackID ID       `json:"stack_id"`
	Aliases []string `json:"aliases,omitempty"`
}

// Adapter is the minimal contract every stack adapter implements.
//
// Info returns stable identity and canonical metadata. ParseSelector returns
// handled=false and a nil error when the selector does not address this
// adapter; it returns an error when the selector addresses the adapter but
// cannot be parsed. Detect only inspects the supplied ProjectContext and must
// be deterministic. Resolve produces the concrete stack specification for one
// request; when Request.Source is SourceDefault it is responsible for applying
// the default policy (currently latest stable C# supported by the latest
// stable .NET LTS SDK), rather than the core package hardcoding versions.
type Adapter interface {
	Info() AdapterInfo
	ParseSelector(selector string) (request Request, handled bool, err error)
	Detect(ctx context.Context, project *ProjectContext) ([]Evidence, error)
	Resolve(ctx context.Context, input ResolveInput) (Spec, error)
}

// ResolveInput is the input passed to Adapter.Resolve.
type ResolveInput struct {
	// Request describes the selection being resolved.
	Request Request `json:"request"`
	// Project is the project context examined for an inferred selection. It
	// may be nil for explicit selections and when no project was supplied.
	Project *ProjectContext `json:"-"`
	// Evidence is the ordered detection evidence supporting the request.
	Evidence []Evidence `json:"evidence,omitempty"`
}

// PromptGenerator is an optional capability for stack-specific prompt text.
type PromptGenerator interface {
	// BuildPrompt appends stack-specific evaluation context to a task prompt.
	BuildPrompt(prompt string, resolved Resolved) (string, error)
}

// Diagnostic describes one stack-specific project or environment diagnostic.
type Diagnostic struct {
	Severity string `json:"severity"`
	Code     string `json:"code,omitempty"`
	Message  string `json:"message"`
	Path     string `json:"path,omitempty"`
}

// DiagnosticsProvider is an optional capability for stack-specific diagnostics.
type DiagnosticsProvider interface {
	Diagnostics(ctx context.Context, project *ProjectContext) ([]Diagnostic, error)
}

// SourcePolicy describes stack-specific constraints for submitted source.
type SourcePolicy struct {
	AllowedExtensions  []string `json:"allowed_extensions,omitempty"`
	ForbiddenPatterns  []string `json:"forbidden_patterns,omitempty"`
	ForbidDependencies bool     `json:"forbid_dependencies,omitempty"`
}

// SourcePolicyProvider is an optional capability for source policy rules.
type SourcePolicyProvider interface {
	SourceRules(resolved Resolved) (SourcePolicy, error)
}

// QualitySignal is one language-specific quality observation.
type QualitySignal struct {
	Name   string `json:"name"`
	Value  string `json:"value,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// QualitySignalProvider is an optional capability for code quality signals.
type QualitySignalProvider interface {
	QualitySignals(ctx context.Context, project *ProjectContext) ([]QualitySignal, error)
}

// ToolchainProbe is an optional capability for probing installed toolchains.
type ToolchainProbe interface {
	ProbeToolchain(ctx context.Context) ([]ToolchainVersion, error)
}

// EnvironmentRequirements describes extra environment requirements of a stack.
type EnvironmentRequirements struct {
	Tools []ToolchainVersion `json:"tools,omitempty"`
	Env   []string           `json:"env,omitempty"`
}

// EnvironmentRequirementsProvider is an optional capability for declaring
// environment requirements.
type EnvironmentRequirementsProvider interface {
	EnvironmentRequirements() EnvironmentRequirements
}

// SystemPrompter supplies the default system prompt for a stack.
type SystemPrompter interface {
	SystemPrompt(resolved Resolved) string
}

// CommandProvider supplies trusted shell commands. BuildCommand may return ""
// when the stack has no build or check step.
type CommandProvider interface {
	BuildCommand(resolved Resolved) (string, error)
	RunCommand(resolved Resolved, args []string) (string, error)
}

// Canary is a known-good program that proves that the toolchain works.
type Canary struct {
	Files  map[string]string // relative path -> content
	Marker string            // first stdout line
}

// CanaryProvider supplies a canary program. stdout must be Marker on line 1
// and the toolchain/runtime version on line 2.
type CanaryProvider interface {
	Canary(resolved Resolved) (Canary, error)
}

// BuildReport summarises compiler output.
type BuildReport struct {
	Warnings int
	Errors   int
	DeadCode bool
}

// BuildLogParser parses compiler output into a build report.
type BuildLogParser interface {
	ParseBuildLog(log string) BuildReport
}

// ImageProvider supplies the default container image.
type ImageProvider interface {
	DefaultImage(resolved Resolved) string
}

// ExecutableAdapter is an adapter that can be benchmarked end to end.
type ExecutableAdapter interface {
	Adapter
	SystemPrompter
	PromptGenerator
	CommandProvider
	CanaryProvider
	BuildLogParser
	ImageProvider
	SourcePolicyProvider
}

// QuoteShellArg quotes one argument for /bin/sh using single quotes.
func QuoteShellArg(arg string) string {
	return "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
}
