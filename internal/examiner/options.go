package examiner

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/eggoor/codeprobe/internal/execution"
	"github.com/eggoor/codeprobe/internal/inference"
)

// Options configures one benchmark run.
type Options struct {
	// Root is the CodeProbe workspace root.
	Root string
	// ModelName is the directory name below models/.
	ModelName string
	// TaskIDs optionally limits the run to a subset of tasks.
	TaskIDs []string

	Attempts    int
	Seed        *int64
	MaxTokens   int
	Temperature *float64
	TopP        *float64
	TopK        *int
	Stop        []string

	Streaming bool
	// StreamingSet distinguishes an explicit false from the default. Unless it
	// is set, streaming is enabled so TTFT is measurable.
	StreamingSet    bool
	TargetFramework string
	RequestTimeout  time.Duration
	SystemPrompt    string

	BackendName       string
	DockerImage       string
	DockerBinary      string
	SandboxExecBinary string
	Limits            execution.Limits

	Warmup bool
	// ResultsRoot defaults to <Root>/results.
	ResultsRoot string

	// Endpoint overrides the model registry base URL.
	BaseURL string
	APIKey  string

	// ExaminerBaseURL is the inference endpoint used by the examining agent,
	// when it is distinct from or explicitly shared with the testee endpoint.
	// When empty, examiner/server.json records null fields with reasons.
	ExaminerBaseURL string
	ExaminerAPIKey  string

	Harness               string
	HarnessVersion        string
	ExaminerProvider      string
	ExaminerModel         string
	ExaminerVersion       string
	ExaminerContextWindow int
	SessionID             string

	Now func() time.Time
}

// OutputFormatInstructions is appended to every task prompt so submissions
// are machine-extractable.
const OutputFormatInstructions = `
## Response format

Return the complete project as fenced code blocks. Put the relative file path in the fence info string using ` + "`file=`" + `, for example:

` + "```csharp file=Program.cs" + `
Console.WriteLine("hello");
` + "```" + `

` + "```xml file=App.csproj" + `
<Project Sdk="Microsoft.NET.Sdk">
  <PropertyGroup>
    <OutputType>Exe</OutputType>
    <TargetFramework>net10.0</TargetFramework>
  </PropertyGroup>
</Project>
` + "```" + `

Rules:

- Include every file required to build and run the project.
- Use the exact target framework from the evaluation context.
- Do not reference third-party NuGet packages or other projects.
- Do not write explanations or any text outside the fenced code blocks.
`

// DefaultSystemPrompt is recorded by hash in run.json.
const DefaultSystemPrompt = `You are a precise C# engineer. Implement the requested console application exactly. Return only fenced code blocks with file= path attributes. Never use third-party packages.`

var targetFrameworkPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9._-]*$`)

func (o Options) withDefaults() (Options, error) {
	if strings.TrimSpace(o.Root) == "" {
		return o, errors.New("workspace root is required")
	}
	if strings.TrimSpace(o.ModelName) == "" {
		return o, errors.New("model name is required")
	}
	if strings.ContainsAny(o.ModelName, `/\`) || strings.Contains(o.ModelName, "..") {
		return o, fmt.Errorf("invalid model name %q", o.ModelName)
	}
	if strings.TrimSpace(o.BaseURL) != "" {
		if err := inference.ValidateBaseURL(o.BaseURL); err != nil {
			return o, err
		}
	}
	if strings.TrimSpace(o.ExaminerBaseURL) != "" {
		if err := inference.ValidateBaseURL(o.ExaminerBaseURL); err != nil {
			return o, fmt.Errorf("examiner base URL: %w", err)
		}
	}
	if o.Attempts == 0 {
		o.Attempts = 1
	}
	if o.Attempts < 1 {
		return o, fmt.Errorf("attempts must be at least 1")
	}
	if !o.StreamingSet {
		o.Streaming = true
	}
	if o.MaxTokens <= 0 {
		o.MaxTokens = 4096
	}
	if o.Temperature == nil {
		value := 0.2
		o.Temperature = &value
	}
	if o.TopP == nil {
		value := 0.95
		o.TopP = &value
	}
	if o.Seed == nil {
		value := int64(42)
		o.Seed = &value
	}
	if o.TargetFramework == "" {
		o.TargetFramework = "net10.0"
	}
	if !targetFrameworkPattern.MatchString(o.TargetFramework) {
		return o, fmt.Errorf("invalid target framework %q", o.TargetFramework)
	}
	if o.RequestTimeout <= 0 {
		o.RequestTimeout = 30 * time.Minute
	}
	if o.SystemPrompt == "" {
		o.SystemPrompt = DefaultSystemPrompt
	}
	if o.BackendName == "" {
		o.BackendName = "auto"
	}
	if o.Now == nil {
		o.Now = func() time.Time { return time.Now().UTC() }
	}
	if o.ResultsRoot == "" {
		if o.Root == "" {
			return o, errors.New("results root is required")
		}
		o.ResultsRoot = "results"
	}
	if o.Harness == "" {
		o.Harness = "codeprobe"
	}
	if o.HarnessVersion == "" {
		o.HarnessVersion = "dev"
	}
	return o, nil
}

// BuildPrompt appends the evaluation context and response format to a task
// prompt. The returned text is exactly what is sent to the model.
func BuildPrompt(prompt, targetFramework string) string {
	var builder strings.Builder
	builder.WriteString(prompt)
	builder.WriteString("\n\n## Evaluation context\n\n")
	builder.WriteString("- Target framework: `" + targetFramework + "`\n")
	builder.WriteString("- Language: C# (.NET console application)\n")
	builder.WriteString("- The project is built with `dotnet build` in Release configuration.\n")
	builder.WriteString(OutputFormatInstructions)
	return builder.String()
}
