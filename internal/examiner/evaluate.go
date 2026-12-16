package examiner

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/eggoor/codeprobe/internal/execution"
	"github.com/eggoor/codeprobe/internal/measurement"
	"github.com/eggoor/codeprobe/internal/scoring"
	"github.com/eggoor/codeprobe/internal/task"
)

var buildDiagnosticPattern = regexp.MustCompile(`(?m)(?:^|[\s:])(warning|error)\s+([A-Za-z]{2,})[0-9]{2,}`)
var summaryDiagnosticPattern = regexp.MustCompile(`(?i)(warning\(s\)|error\(s\))`)

// BuildDiagnostics counts unique compiler warnings and errors in a build log.
// MSBuild prints the same diagnostic more than once (inline and in the failure
// summary), so identical lines are counted once.
func BuildDiagnostics(log string) (warnings, errors int) {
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
			warnings++
		} else {
			errors++
		}
	}
	return warnings, errors
}

// EvaluateCheck evaluates one deterministic check against a command result.
func EvaluateCheck(check task.Check, workspace string, result execution.Result) scoring.CheckOutcome {
	outcome := scoring.CheckOutcome{
		Name: check.Name,
		Type: check.Type,
	}
	stdout := measurement.NormalizeOutput(result.Stdout)
	stderr := measurement.NormalizeOutput(result.Stderr)

	switch check.Type {
	case task.CheckExitCode:
		expected := 0
		if check.ExitCode != nil {
			expected = *check.ExitCode
		}
		outcome.Expected = fmt.Sprintf("exit code %d", expected)
		outcome.Actual = fmt.Sprintf("exit code %d", result.ExitCode)
		outcome.Passed = !result.TimedOut && result.ExitCode == expected
		if result.TimedOut {
			outcome.Message = "command timed out"
		}
	case task.CheckStdoutEquals:
		outcome.Expected = truncateForReport(check.Value)
		outcome.Actual = truncateForReport(stdout)
		outcome.Passed = stdout == measurement.NormalizeOutput(check.Value)
	case task.CheckStdoutExact:
		exactStdout := normalizeLineEndings(result.Stdout)
		outcome.Expected = truncateForReport(check.Value)
		outcome.Actual = truncateForReport(exactStdout)
		outcome.Passed = exactStdout == normalizeLineEndings(check.Value)
	case task.CheckStdoutContains:
		outcome.Expected = truncateForReport(check.Value)
		outcome.Actual = truncateForReport(stdout)
		outcome.Passed = strings.Contains(stdout, check.Value)
	case task.CheckStdoutAbsent:
		outcome.Expected = "output does not contain " + truncateForReport(check.Value)
		outcome.Actual = truncateForReport(stdout)
		outcome.Passed = !strings.Contains(stdout, check.Value)
	case task.CheckStdoutMatches:
		expression, err := regexp.Compile(check.Value)
		if err != nil {
			outcome.Message = "invalid check regular expression: " + err.Error()
			outcome.Actual = truncateForReport(stdout)
			break
		}
		outcome.Expected = "match /" + check.Value + "/"
		outcome.Actual = truncateForReport(stdout)
		outcome.Passed = expression.MatchString(stdout)
	case task.CheckStderrEquals:
		outcome.Expected = truncateForReport(check.Value)
		outcome.Actual = truncateForReport(stderr)
		outcome.Passed = stderr == measurement.NormalizeOutput(check.Value)
	case task.CheckStderrContains:
		outcome.Expected = truncateForReport(check.Value)
		outcome.Actual = truncateForReport(stderr)
		outcome.Passed = strings.Contains(stderr, check.Value)
	case task.CheckFileExists:
		path, err := safeJoin(workspace, check.Path)
		if err != nil {
			outcome.Message = err.Error()
			break
		}
		info, err := os.Stat(path)
		outcome.Expected = "file exists: " + check.Path
		if err != nil {
			outcome.Actual = "missing"
			outcome.Passed = false
			break
		}
		outcome.Actual = "present"
		outcome.Passed = info.Mode().IsRegular()
		if !info.Mode().IsRegular() {
			outcome.Message = "path exists but is not a regular file"
		}
	default:
		outcome.Message = "unsupported check type " + string(check.Type)
	}
	return outcome
}

func normalizeLineEndings(value string) string {
	value = strings.ReplaceAll(value, "\r\n", "\n")
	return strings.ReplaceAll(value, "\r", "\n")
}

func safeJoin(root, relative string) (string, error) {
	absoluteRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	target := filepath.Join(absoluteRoot, filepath.FromSlash(relative))
	rel, err := filepath.Rel(absoluteRoot, target)
	if err != nil {
		return "", err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path %q escapes the workspace", relative)
	}
	return target, nil
}

func truncateForReport(value string) string {
	const limit = 4000
	if len(value) <= limit {
		return value
	}
	return value[:limit] + "\n[truncated]"
}

// SourceStats counts submitted files, lines, and bytes.
type SourceStats struct {
	Files            int   `json:"files"`
	Lines            int   `json:"lines"`
	Bytes            int64 `json:"bytes"`
	FormattingIssues int   `json:"formatting_issues"`
}

// ComputeSourceStats inspects extracted source files under directory.
func ComputeSourceStats(directory string, files []execution.SourceFile) SourceStats {
	stats := SourceStats{Files: len(files)}
	for _, file := range files {
		path, err := safeJoin(directory, file.Path)
		if err != nil {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		stats.Bytes += int64(len(data))
		stats.Lines += lineCount(string(data))
		if hasFormattingIssue(string(data)) {
			stats.FormattingIssues++
		}
	}
	return stats
}

func lineCount(value string) int {
	if value == "" {
		return 0
	}
	count := strings.Count(value, "\n")
	if !strings.HasSuffix(value, "\n") {
		count++
	}
	return count
}

func hasFormattingIssue(value string) bool {
	for _, line := range strings.Split(value, "\n") {
		if strings.TrimRight(line, " \t") != line {
			return true
		}
	}
	return false
}

// FormatTestLog renders a deterministic test log.
func FormatTestLog(results []execution.Result, checks []scoring.CheckOutcome, backend string) string {
	var builder strings.Builder
	builder.WriteString("# backend: " + backend + "\n")
	builder.WriteString(fmt.Sprintf("# runs: %d\n", len(results)))
	for _, result := range results {
		builder.WriteString("\n## run: " + result.Name + "\n")
		builder.WriteString("$ " + result.Command + "\n")
		builder.WriteString(fmt.Sprintf("# exit_code: %d\n", result.ExitCode))
		builder.WriteString(fmt.Sprintf("# duration_ms: %.3f\n", result.DurationMS))
		if result.TimedOut {
			builder.WriteString("# timed_out: true\n")
		}
		if result.Error != "" {
			builder.WriteString("# error: " + result.Error + "\n")
		}
		builder.WriteString("\n[stdout]\n")
		builder.WriteString(result.Stdout)
		if result.Stdout != "" && !strings.HasSuffix(result.Stdout, "\n") {
			builder.WriteByte('\n')
		}
		builder.WriteString("\n[stderr]\n")
		builder.WriteString(result.Stderr)
		if result.Stderr != "" && !strings.HasSuffix(result.Stderr, "\n") {
			builder.WriteByte('\n')
		}
	}
	// Render all checks in order once; command association is preserved by the
	// run headings above.
	builder.WriteString("\n## checks\n")
	for _, check := range checks {
		status := "PASS"
		if !check.Passed {
			status = "FAIL"
		}
		builder.WriteString(fmt.Sprintf("%s %s (%s)\n", status, check.Name, check.Type))
		if !check.Passed {
			if check.Expected != "" {
				builder.WriteString("  expected: " + singleLine(check.Expected) + "\n")
			}
			if check.Actual != "" {
				builder.WriteString("  actual:   " + singleLine(check.Actual) + "\n")
			}
			if check.Message != "" {
				builder.WriteString("  message:  " + check.Message + "\n")
			}
		}
	}
	return builder.String()
}

func singleLine(value string) string {
	value = strings.ReplaceAll(value, "\n", `\n`)
	return value
}

// SortChecks keeps deterministic ordering for reports.
func SortChecks(checks []scoring.CheckOutcome) {
	sort.SliceStable(checks, func(i, j int) bool { return checks[i].Name < checks[j].Name })
}
