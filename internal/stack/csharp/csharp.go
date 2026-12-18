// Package csharp implements the C# on .NET stack adapter.
package csharp

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/eggoor/codeprobe/internal/stack"
)

// DefaultTargetFramework is the latest stable .NET LTS. net11.0 is a
// short-term release, so it is not the default.
const DefaultTargetFramework = "net10.0"

const (
	adapterID      = "codeprobe-csharp"
	adapterVersion = "1"
	canaryMarker   = "codeprobe-toolchain-ok"
)

const (
	kindProjectFile = "project_file"
	kindSourceFile  = "source_file"
)

var targetFrameworkPattern = regexp.MustCompile(`^net[0-9]+\.[0-9]+$`)

var (
	csprojTargetFrameworkPattern = regexp.MustCompile(`(?s)<TargetFramework>\s*([^<]+?)\s*</TargetFramework>`)
	buildDiagnosticPattern       = regexp.MustCompile(`(?m)(?:^|[\s:])(warning|error)\s+([A-Za-z]{2,})[0-9]{2,}`)
	summaryDiagnosticPattern     = regexp.MustCompile(`(?i)(warning\(s\)|error\(s\))`)
)

// Adapter implements the C# on .NET stack adapter.
type Adapter struct{}

// New returns a new C# on .NET adapter.
func New() *Adapter {
	return &Adapter{}
}

var _ stack.ExecutableAdapter = (*Adapter)(nil)

// Info returns stable adapter identity and alias metadata.
func (a *Adapter) Info() stack.AdapterInfo {
	return stack.AdapterInfo{
		ID:      adapterID,
		Version: adapterVersion,
		StackID: stack.IDCSharpDotNet,
		Aliases: []string{"csharp", "c#", "dotnet", ".net"},
	}
}

// ParseSelector parses "<canonical ID or alias>[@<tfm>]".
func (a *Adapter) ParseSelector(selector string) (request stack.Request, handled bool, err error) {
	trimmed := strings.TrimSpace(selector)
	name := trimmed
	suffix := ""
	hasFramework := false
	if idx := strings.Index(trimmed, "@"); idx >= 0 {
		name = trimmed[:idx]
		suffix = trimmed[idx+1:]
		hasFramework = true
	}
	if !isKnownName(name) {
		return stack.Request{}, false, nil
	}
	request.StackID = stack.IDCSharpDotNet
	if !hasFramework {
		return request, true, nil
	}
	targetFramework, ok := normalizeTargetFramework(suffix)
	if !ok {
		return stack.Request{}, true, fmt.Errorf("invalid target framework %q", suffix)
	}
	request.Constraints = map[string]string{"target_framework": targetFramework}
	return request, true, nil
}

// Detect reports reliable project-file evidence and weak C# source evidence.
func (a *Adapter) Detect(ctx context.Context, project *stack.ProjectContext) ([]stack.Evidence, error) {
	if project == nil {
		return nil, nil
	}
	var reliable []stack.Evidence
	var sources []string
	for _, file := range project.Files() {
		if hasIgnoredDir(file.Path) {
			continue
		}
		base := path.Base(file.Path)
		switch {
		case strings.HasSuffix(base, ".csproj"), strings.HasSuffix(base, ".sln"), strings.HasSuffix(base, ".slnx"), base == "global.json":
			reliable = append(reliable, stack.Evidence{
				StackID:   stack.IDCSharpDotNet,
				AdapterID: adapterID,
				Kind:      kindProjectFile,
				Path:      file.Path,
				Reliable:  true,
			})
		case strings.HasSuffix(base, ".cs"):
			sources = append(sources, file.Path)
		}
	}
	sort.Strings(sources)
	if len(sources) > 5 {
		sources = sources[:5]
	}
	evidence := reliable
	for _, source := range sources {
		evidence = append(evidence, stack.Evidence{
			StackID:   stack.IDCSharpDotNet,
			AdapterID: adapterID,
			Kind:      kindSourceFile,
			Path:      source,
			Reliable:  false,
		})
	}
	return evidence, nil
}

// Resolve produces the concrete C# on .NET stack specification.
func (a *Adapter) Resolve(ctx context.Context, input stack.ResolveInput) (stack.Spec, error) {
	targetFramework := DefaultTargetFramework
	explicit := strings.TrimSpace(input.Request.Constraints["target_framework"])
	if explicit != "" {
		normalized, ok := normalizeTargetFramework(explicit)
		if !ok {
			return stack.Spec{}, fmt.Errorf("invalid target framework %q", explicit)
		}
		targetFramework = normalized
	} else if input.Project != nil {
		inferred, ok, err := inferTargetFramework(input.Project)
		if err != nil {
			return stack.Spec{}, err
		}
		if ok {
			targetFramework = inferred
		}
	}
	version := frameworkVersion(targetFramework)
	return stack.Spec{
		ID:          stack.IDCSharpDotNet,
		DisplayName: "C# on .NET",
		Language:    stack.Language{Name: "C#"},
		Runtime:     &stack.Component{Name: ".NET", Version: version},
		Framework:   &stack.Component{Name: "target_framework", Version: targetFramework},
		Toolchain:   []stack.ToolchainVersion{{Name: "dotnet-sdk", Constraint: version}},
	}, nil
}

// SystemPrompt returns the default C# system prompt.
func (a *Adapter) SystemPrompt(resolved stack.Resolved) string {
	return defaultSystemPrompt
}

// BuildPrompt appends C# evaluation context and response format instructions.
func (a *Adapter) BuildPrompt(prompt string, resolved stack.Resolved) (string, error) {
	targetFramework := resolvedTargetFramework(resolved)
	var builder strings.Builder
	builder.WriteString(prompt)
	builder.WriteString("\n\n## Evaluation context\n\n")
	builder.WriteString("- Target framework: `" + targetFramework + "`\n")
	builder.WriteString("- Language: C# (.NET console application)\n")
	builder.WriteString("- The project is built with `dotnet build` in Release configuration.\n")
	builder.WriteString(fmt.Sprintf(outputFormatInstructionsTemplate, targetFramework))
	return builder.String(), nil
}

// BuildCommand returns the trusted build command.
func (a *Adapter) BuildCommand(resolved stack.Resolved) (string, error) {
	return "dotnet build App.csproj -c Release --nologo", nil
}

// RunCommand returns the trusted run command for the supplied arguments.
func (a *Adapter) RunCommand(resolved stack.Resolved, args []string) (string, error) {
	command := "dotnet run --project App.csproj -c Release --no-build"
	if len(args) > 0 {
		quoted := make([]string, len(args))
		for i, arg := range args {
			quoted[i] = stack.QuoteShellArg(arg)
		}
		command += " -- " + strings.Join(quoted, " ")
	}
	return command, nil
}

// Canary returns a known-good console program for the resolved framework.
func (a *Adapter) Canary(resolved stack.Resolved) (stack.Canary, error) {
	targetFramework := resolvedTargetFramework(resolved)
	csproj := fmt.Sprintf(`<Project Sdk="Microsoft.NET.Sdk">
  <PropertyGroup>
    <OutputType>Exe</OutputType>
    <TargetFramework>%s</TargetFramework>
    <ImplicitUsings>enable</ImplicitUsings>
  </PropertyGroup>
</Project>
`, targetFramework)
	program := fmt.Sprintf("Console.WriteLine(%q);\nConsole.WriteLine(System.Environment.Version);\n", canaryMarker)
	return stack.Canary{
		Files: map[string]string{
			"App.csproj": csproj,
			"Program.cs": program,
		},
		Marker: canaryMarker,
	}, nil
}

// ParseBuildLog counts unique compiler diagnostics and detects dead-code warnings.
func (a *Adapter) ParseBuildLog(log string) stack.BuildReport {
	report := stack.BuildReport{}
	seen := make(map[string]bool)
	for _, line := range strings.Split(log, "\n") {
		if summaryDiagnosticPattern.MatchString(line) {
			continue
		}
		match := buildDiagnosticPattern.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		key := strings.TrimSpace(line)
		if seen[key] {
			continue
		}
		seen[key] = true
		if strings.EqualFold(match[1], "warning") {
			report.Warnings++
		} else {
			report.Errors++
		}
	}
	upper := strings.ToUpper(log)
	report.DeadCode = strings.Contains(upper, "CS0168") || strings.Contains(upper, "CS0219") || strings.Contains(upper, "CS8321")
	return report
}

// DefaultImage returns the default .NET SDK container image.
func (a *Adapter) DefaultImage(resolved stack.Resolved) string {
	return "mcr.microsoft.com/dotnet/sdk:" + frameworkVersion(resolvedTargetFramework(resolved))
}

// SourceRules returns the source policy for C# submissions.
func (a *Adapter) SourceRules(resolved stack.Resolved) (stack.SourcePolicy, error) {
	return stack.SourcePolicy{
		ForbidDependencies: true,
		ForbiddenPatterns: []string{
			`(?i)<PackageReference\b`,
			`(?i)<ProjectReference\b`,
			`(?m)^#:package\b`,
		},
	}, nil
}

func isKnownName(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "csharp-dotnet", "csharp", "c#", "dotnet", ".net":
		return true
	default:
		return false
	}
}

func normalizeTargetFramework(value string) (string, bool) {
	normalized := strings.ToLower(strings.TrimSpace(value))
	if normalized == "" {
		return "", false
	}
	if !strings.HasPrefix(normalized, "net") {
		normalized = "net" + normalized
	}
	if !targetFrameworkPattern.MatchString(normalized) {
		return "", false
	}
	return normalized, true
}

func frameworkVersion(targetFramework string) string {
	value, ok := normalizeTargetFramework(targetFramework)
	if !ok {
		return strings.TrimPrefix(targetFramework, "net")
	}
	return strings.TrimPrefix(value, "net")
}

func resolvedTargetFramework(resolved stack.Resolved) string {
	if resolved.Spec.Framework != nil && strings.TrimSpace(resolved.Spec.Framework.Version) != "" {
		if normalized, ok := normalizeTargetFramework(resolved.Spec.Framework.Version); ok {
			return normalized
		}
		return resolved.Spec.Framework.Version
	}
	return DefaultTargetFramework
}

func hasIgnoredDir(rel string) bool {
	segments := strings.Split(rel, "/")
	for _, segment := range segments[:len(segments)-1] {
		if segment == "bin" || segment == "obj" {
			return true
		}
	}
	return false
}

func inferTargetFramework(project *stack.ProjectContext) (string, bool, error) {
	values := make(map[string]struct{})
	for _, file := range project.Files() {
		if hasIgnoredDir(file.Path) || !strings.HasSuffix(file.Path, ".csproj") {
			continue
		}
		data, err := project.ReadFile(file.Path)
		if err != nil {
			return "", false, fmt.Errorf("read %s: %w", file.Path, err)
		}
		for _, match := range csprojTargetFrameworkPattern.FindAllStringSubmatch(string(data), -1) {
			values[strings.TrimSpace(match[1])] = struct{}{}
		}
	}
	if len(values) != 1 {
		return "", false, nil
	}
	for value := range values {
		normalized, ok := normalizeTargetFramework(value)
		if !ok {
			return "", false, nil
		}
		return normalized, true, nil
	}
	return "", false, nil
}

const defaultSystemPrompt = `You are a precise C# engineer. Implement the requested console application exactly. Return only fenced code blocks with file= path attributes. Never use third-party packages.`

const outputFormatInstructionsTemplate = `
## Response format

Return the complete project as fenced code blocks. Put the relative file path in the fence info string using ` + "`file=`" + `, for example:

` + "```csharp file=Program.cs" + `
Console.WriteLine("hello");
` + "```" + `

` + "```xml file=App.csproj" + `
<Project Sdk="Microsoft.NET.Sdk">
  <PropertyGroup>
    <OutputType>Exe</OutputType>
    <TargetFramework>%s</TargetFramework>
    <ImplicitUsings>enable</ImplicitUsings>
  </PropertyGroup>
</Project>
` + "```" + `

Rules:

- Include every file required to build and run the project.
- Use the exact target framework from the evaluation context.
- Do not reference third-party NuGet packages or other projects.
- Do not write explanations or any text outside the fenced code blocks.
`
