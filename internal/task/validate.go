package task

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Validate checks whether a task has the minimum required definition.
func Validate(task Task) error {
	var problems []string

	if strings.TrimSpace(task.ID) == "" {
		problems = append(problems, "task ID is required")
	}
	if strings.TrimSpace(task.Title) == "" {
		problems = append(problems, "task title is required")
	}
	if !task.Difficulty.Valid() {
		problems = append(problems, fmt.Sprintf("unsupported difficulty %q", task.Difficulty))
	}
	if strings.TrimSpace(task.Language) == "" {
		problems = append(problems, "task language is required")
	}
	if err := validateStackID(task.StackID); err != nil {
		problems = append(problems, err.Error())
	}
	if err := validateStackRequirements(task.StackRequirements); err != nil {
		problems = append(problems, err.Error())
	}
	if strings.TrimSpace(task.Description) == "" {
		problems = append(problems, "task description is required")
	}
	if len(task.Requirements) == 0 {
		problems = append(problems, "at least one requirement is required")
	}
	if len(task.AcceptanceCriteria) == 0 {
		problems = append(problems, "at least one acceptance criterion is required")
	}
	if task.TimeoutSeconds <= 0 {
		problems = append(problems, "timeout must be positive")
	}

	for i, run := range task.Runs {
		if err := validateRun(run); err != nil {
			problems = append(problems, fmt.Sprintf("run %d: %v", i+1, err))
		}
	}
	if err := validateStarterFiles(task.StarterFiles); err != nil {
		problems = append(problems, err.Error())
	}
	if err := validateSourcePolicy(task.SourcePolicy); err != nil {
		problems = append(problems, err.Error())
	}
	if err := ValidateNeutral(task); err != nil {
		problems = append(problems, err.Error())
	}

	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}

// ValidateExecutable checks the additional information required to actually
// evaluate a task. It is separate from Validate so callers can use Task as a
// lightweight catalog record.
func ValidateExecutable(task Task) error {
	var problems []string
	if err := Validate(task); err != nil {
		problems = append(problems, err.Error())
	}
	if strings.TrimSpace(task.Prompt) == "" {
		problems = append(problems, "task prompt is required")
	}
	if len(task.Runs) == 0 {
		problems = append(problems, "at least one execution run is required")
	}
	if countChecks(task) == 0 {
		problems = append(problems, "at least one deterministic check is required")
	}

	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}

// ValidateNeutral checks language-neutral task rules. Raw shell commands and
// build commands require an explicit stack_id; neutral tasks use args.
func ValidateNeutral(task Task) error {
	var problems []string
	stackID := strings.TrimSpace(task.StackID)
	explicit := stackID != "" && stackID != StackAuto
	if strings.TrimSpace(task.BuildCommand) != "" && !explicit {
		problems = append(problems, "build command requires an explicit stack_id")
	}
	for i, run := range task.Runs {
		if strings.TrimSpace(run.Command) != "" && !explicit {
			problems = append(problems, fmt.Sprintf("run %d: raw command requires an explicit stack_id", i+1))
		}
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}

// Checks returns all deterministic checks in execution order.
func (t Task) Checks() []Check {
	var checks []Check
	for _, run := range t.Runs {
		checks = append(checks, run.Checks...)
	}
	return checks
}

// CheckCount returns the total number of deterministic checks.
func (t Task) CheckCount() int {
	return countChecks(t)
}

func countChecks(task Task) int {
	count := 0
	for _, run := range task.Runs {
		count += len(run.Checks)
	}
	return count
}

func validateRun(run RunSpec) error {
	var problems []string
	if strings.TrimSpace(run.Name) == "" {
		problems = append(problems, "name is required")
	}
	if strings.TrimSpace(run.Command) != "" && len(run.Args) > 0 {
		problems = append(problems, "args cannot be combined with command")
	}
	for _, arg := range run.Args {
		if strings.ContainsRune(arg, '\x00') {
			problems = append(problems, "argument must not contain a NUL byte")
			break
		}
	}
	if run.TimeoutSeconds < 0 {
		problems = append(problems, "timeout cannot be negative")
	}
	if len(run.Checks) == 0 {
		problems = append(problems, "at least one check is required")
	}
	seen := make(map[string]bool)
	for _, check := range run.Checks {
		if seen[check.Name] {
			problems = append(problems, fmt.Sprintf("duplicate check name %q", check.Name))
		}
		seen[check.Name] = true
		if err := check.Validate(); err != nil {
			problems = append(problems, err.Error())
		}
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}

func validateStackID(id string) error {
	if strings.TrimSpace(id) == "" {
		return nil
	}
	if id != strings.TrimSpace(id) {
		return fmt.Errorf("stack_id %q must not have leading or trailing whitespace", id)
	}
	if id == StackAuto {
		return nil
	}
	if !validCanonicalStackID(id) {
		return fmt.Errorf("stack_id %q is not a canonical stack ID or %q", id, StackAuto)
	}
	return nil
}

func validCanonicalStackID(id string) bool {
	if id == "" {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		switch {
		case c >= 'a' && c <= 'z':
		case c >= '0' && c <= '9':
		case c == '-' || c == '_' || c == '.':
			if i == 0 {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func validateStarterFiles(starterFiles map[string][]StarterFile) error {
	var problems []string
	for stackID, files := range starterFiles {
		if !validCanonicalStackID(stackID) {
			problems = append(problems, fmt.Sprintf("starter files stack_id %q is not a canonical stack ID", stackID))
		}
		seen := make(map[string]bool)
		for _, file := range files {
			if err := ValidateRelativePath(file.Path); err != nil {
				problems = append(problems, fmt.Sprintf("starter file %q in stack %q: %v", file.Path, stackID, err))
			} else {
				lower := strings.ToLower(file.Path)
				if seen[lower] {
					problems = append(problems, fmt.Sprintf("starter file %q in stack %q is duplicated", file.Path, stackID))
				}
				seen[lower] = true
			}
			if strings.TrimSpace(file.Language) == "" {
				problems = append(problems, fmt.Sprintf("starter file %q in stack %q: language is required", file.Path, stackID))
			}
		}
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}

func validateStackRequirements(requirements *StackRequirements) error {
	if requirements == nil {
		return nil
	}
	var problems []string
	configured := false
	fields := []struct {
		name  string
		value string
	}{
		{"language", requirements.Language},
		{"framework", requirements.Framework},
		{"runtime", requirements.Runtime},
	}
	for _, field := range fields {
		if field.value == "" {
			continue
		}
		configured = true
		if strings.TrimSpace(field.value) == "" {
			problems = append(problems, fmt.Sprintf("stack requirement %s must not be blank", field.name))
			continue
		}
		if field.value != strings.TrimSpace(field.value) {
			problems = append(problems, fmt.Sprintf("stack requirement %s must not have leading or trailing whitespace", field.name))
		}
	}
	if !configured {
		problems = append(problems, "stack requirements must declare at least one of language, framework, or runtime")
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}

func validateSourcePolicy(policy SourcePolicy) error {
	var problems []string
	if policy.MaxFiles < 0 {
		problems = append(problems, "source policy max_files cannot be negative")
	}
	if policy.MaxBytes < 0 {
		problems = append(problems, "source policy max_bytes cannot be negative")
	}
	for _, pattern := range policy.ForbiddenPatterns {
		if pattern == "" {
			problems = append(problems, "source policy contains an empty forbidden pattern")
			continue
		}
		if _, err := regexp.Compile(pattern); err != nil {
			problems = append(problems, fmt.Sprintf("invalid source policy pattern %q: %v", pattern, err))
		}
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}
