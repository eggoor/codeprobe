// Package python implements the Python (CPython) stack adapter.
package python

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/eggoor/codeprobe/internal/stack"
)

// ID is the canonical identifier of the Python (CPython) stack.
const ID stack.ID = "python-cpython"

const (
	adapterID      = "codeprobe-python"
	adapterVersion = "1"
	canaryMarker   = "codeprobe-toolchain-ok"
)

const (
	kindProjectFile = "project_file"
	kindSourceFile  = "source_file"
)

var versionPattern = regexp.MustCompile(`^3\.[0-9]+$`)

// Adapter implements the Python (CPython) stack adapter.
type Adapter struct{}

// New returns a new Python (CPython) adapter.
func New() *Adapter {
	return &Adapter{}
}

var _ stack.ExecutableAdapter = (*Adapter)(nil)

// Info returns stable adapter identity and alias metadata.
func (a *Adapter) Info() stack.AdapterInfo {
	return stack.AdapterInfo{
		ID:      adapterID,
		Version: adapterVersion,
		StackID: ID,
		Aliases: []string{"python", "python3", "cpython"},
	}
}

// ParseSelector parses "<canonical ID or alias>[@<major>.<minor>]".
func (a *Adapter) ParseSelector(selector string) (request stack.Request, handled bool, err error) {
	trimmed := strings.TrimSpace(selector)
	name := trimmed
	suffix := ""
	hasVersion := false
	if idx := strings.Index(trimmed, "@"); idx >= 0 {
		name = trimmed[:idx]
		suffix = trimmed[idx+1:]
		hasVersion = true
	}
	if !isKnownName(name) {
		return stack.Request{}, false, nil
	}
	request.StackID = ID
	if !hasVersion {
		return request, true, nil
	}
	if !versionPattern.MatchString(suffix) {
		return stack.Request{}, true, fmt.Errorf("invalid Python version %q", suffix)
	}
	request.Constraints = map[string]string{"version": suffix}
	return request, true, nil
}

// Detect reports reliable project-file evidence and weak Python source evidence.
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
		case base == "pyproject.toml", base == "setup.py", base == "setup.cfg", base == "requirements.txt", base == "Pipfile":
			reliable = append(reliable, stack.Evidence{
				StackID:   ID,
				AdapterID: adapterID,
				Kind:      kindProjectFile,
				Path:      file.Path,
				Reliable:  true,
			})
		case strings.HasSuffix(base, ".py"):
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
			StackID:   ID,
			AdapterID: adapterID,
			Kind:      kindSourceFile,
			Path:      source,
			Reliable:  false,
		})
	}
	return evidence, nil
}

// Resolve produces the concrete Python (CPython) stack specification.
func (a *Adapter) Resolve(ctx context.Context, input stack.ResolveInput) (stack.Spec, error) {
	version := strings.TrimSpace(input.Request.Constraints["version"])
	if version != "" && !versionPattern.MatchString(version) {
		return stack.Spec{}, fmt.Errorf("invalid Python version %q", version)
	}
	constraint := version
	if constraint == "" {
		constraint = "3"
	}
	return stack.Spec{
		ID:          ID,
		DisplayName: "Python (CPython)",
		Language:    stack.Language{Name: "Python", Version: version},
		Runtime: &stack.Component{
			Name:       "CPython",
			Version:    version,
			Constraint: constraint,
		},
		Framework: nil,
		Toolchain: []stack.ToolchainVersion{{Name: "python3", Constraint: constraint}},
	}, nil
}

// SystemPrompt returns the default Python system prompt.
func (a *Adapter) SystemPrompt(resolved stack.Resolved) string {
	return defaultSystemPrompt
}

// BuildPrompt appends Python evaluation context and response format instructions.
func (a *Adapter) BuildPrompt(prompt string, resolved stack.Resolved) (string, error) {
	version := resolvedVersion(resolved)
	versionText := version
	if versionText == "" {
		versionText = "the latest stable CPython 3"
	}
	var builder strings.Builder
	builder.WriteString(prompt)
	builder.WriteString("\n\n## Evaluation context\n\n")
	builder.WriteString("- Language: Python (CPython)\n")
	builder.WriteString("- Version: " + versionText + "\n")
	builder.WriteString("- Entry point: `main.py` in the project root, started as `python3 main.py <args>`.\n")
	builder.WriteString("- Every file is syntax-checked first with `compile()` before the program runs.\n")
	builder.WriteString(outputFormatInstructions)
	return builder.String(), nil
}

// BuildCommand returns the trusted build command.
func (a *Adapter) BuildCommand(resolved stack.Resolved) (string, error) {
	return "python3 -S -B -c " + stack.QuoteShellArg(buildCheckProgram), nil
}

// RunCommand returns the trusted run command for the supplied arguments.
func (a *Adapter) RunCommand(resolved stack.Resolved, args []string) (string, error) {
	command := "python3 -S -B main.py"
	if len(args) > 0 {
		quoted := make([]string, len(args))
		for i, arg := range args {
			quoted[i] = stack.QuoteShellArg(arg)
		}
		command += " " + strings.Join(quoted, " ")
	}
	return command, nil
}

// Canary returns a known-good program for the resolved Python version.
func (a *Adapter) Canary(resolved stack.Resolved) (stack.Canary, error) {
	version := resolvedVersion(resolved)
	var program string
	if version == "" {
		program = canaryProgramTemplate
	} else {
		pair, ok := versionTuple(version)
		if !ok {
			return stack.Canary{}, fmt.Errorf("invalid Python version %q", version)
		}
		program = fmt.Sprintf(`import platform
import sys

if sys.version_info[:2] != (%s):
    print("error: Python %s is required, found " + platform.python_version(), file=sys.stderr)
    sys.exit(1)

print(%q)
print(platform.python_version())
`, pair, version, canaryMarker)
	}
	return stack.Canary{
		Files: map[string]string{
			"main.py": program,
		},
		Marker: canaryMarker,
	}, nil
}

// ParseBuildLog counts unique Python syntax errors and warnings.
func (a *Adapter) ParseBuildLog(log string) stack.BuildReport {
	report := stack.BuildReport{}
	seenErrors := make(map[string]bool)
	seenWarnings := make(map[string]bool)
	for _, line := range strings.Split(log, "\n") {
		key := strings.TrimSpace(line)
		if key == "" {
			continue
		}
		if strings.Contains(line, ": error ") && !seenErrors[key] {
			seenErrors[key] = true
			report.Errors++
		}
		if strings.Contains(line, "SyntaxWarning") && !seenWarnings[key] {
			seenWarnings[key] = true
			report.Warnings++
		}
	}
	report.DeadCode = false
	return report
}

// DefaultImage returns the default Python container image.
func (a *Adapter) DefaultImage(resolved stack.Resolved) string {
	version := resolvedVersion(resolved)
	if version == "" {
		version = "3"
	}
	return "python:" + version + "-slim"
}

// SourceRules returns the source policy for Python submissions.
func (a *Adapter) SourceRules(resolved stack.Resolved) (stack.SourcePolicy, error) {
	return stack.SourcePolicy{
		ForbidDependencies: true,
		ForbiddenPatterns: []string{
			`(?m)^\s*(?:import|from)\s+(?:pip|ensurepip)\b`,
			`(?s)\b(?:subprocess\.\w+|os\.system|os\.popen|runpy\.\w+)\s*\([^)]*\b(?:pip|ensurepip)\b`,
			`(?i)\bpython[0-9.]*\s+-m\s+(?:pip|ensurepip)\b`,
			`(?i)\b(?:pip|ensurepip)\b\s+install\b`,
		},
	}, nil
}

func isKnownName(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "python-cpython", "python", "python3", "cpython":
		return true
	default:
		return false
	}
}

func resolvedVersion(resolved stack.Resolved) string {
	if resolved.Spec.Runtime != nil && strings.TrimSpace(resolved.Spec.Runtime.Version) != "" {
		return strings.TrimSpace(resolved.Spec.Runtime.Version)
	}
	return strings.TrimSpace(resolved.Spec.Language.Version)
}

func versionTuple(version string) (string, bool) {
	if !versionPattern.MatchString(version) {
		return "", false
	}
	parts := strings.SplitN(version, ".", 2)
	major, err := strconv.Atoi(parts[0])
	if err != nil {
		return "", false
	}
	minor, err := strconv.Atoi(parts[1])
	if err != nil {
		return "", false
	}
	return fmt.Sprintf("%d, %d", major, minor), true
}

func hasIgnoredDir(rel string) bool {
	segments := strings.Split(rel, "/")
	for _, segment := range segments {
		switch segment {
		case ".venv", "venv", "node_modules", "__pycache__", "site-packages":
			return true
		}
	}
	return false
}

const defaultSystemPrompt = `You are a precise Python engineer. Implement the requested console application exactly. Return only fenced code blocks with file= path attributes. Use only the Python standard library and never use third-party packages.`

const canaryProgramTemplate = `import platform

print("codeprobe-toolchain-ok")
print(platform.python_version())
`

const buildCheckProgram = `import os
import sys

failed = False
if not os.path.isfile("main.py"):
    print("main.py: error: missing entry point main.py", file=sys.stderr)
    failed = True
paths = []
for root, dirs, files in os.walk("."):
    dirs[:] = sorted(name for name in dirs if not name.startswith("."))
    for name in sorted(files):
        if name.endswith(".py"):
            paths.append(os.path.join(root, name))
for path in sorted(paths):
    display = path[2:] if path.startswith("./") else path
    with open(path, "rb") as handle:
        source = handle.read()
    try:
        compile(source, display, "exec")
    except SyntaxError as error:
        line = error.lineno or 1
        print("%s:%d: error SyntaxError: %s" % (display, line, error.msg), file=sys.stderr)
        failed = True
    except ValueError as error:
        print("%s:1: error SyntaxError: %s" % (display, error), file=sys.stderr)
        failed = True
if failed:
    sys.exit(1)`

const outputFormatInstructions = `
## Response format

Return the complete project as fenced code blocks. Put the relative file path in the fence info string using ` + "`file=`" + `, for example:

` + "```python file=main.py" + `
import sys

def main():
    print(repr(sys.argv[1:]))

if __name__ == "__main__":
    main()
` + "```" + `

Rules:

- Include every file required to run the project.
- Use only the Python standard library; do not use third-party packages.
- Do not install dependencies or invoke pip.
- Do not write explanations or any text outside the fenced code blocks.
`
