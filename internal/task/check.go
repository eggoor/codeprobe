package task

import (
	"fmt"
	"path"
	"regexp"
	"strings"
)

// CheckType identifies a deterministic acceptance check.
type CheckType string

const (
	CheckExitCode       CheckType = "exit_code"
	CheckStdoutEquals   CheckType = "stdout_equals"
	CheckStdoutExact    CheckType = "stdout_exact"
	CheckStdoutContains CheckType = "stdout_contains"
	CheckStdoutMatches  CheckType = "stdout_matches"
	CheckStdoutAbsent   CheckType = "stdout_not_contains"
	CheckStderrEquals   CheckType = "stderr_equals"
	CheckStderrContains CheckType = "stderr_contains"
	CheckFileExists     CheckType = "file_exists"
)

// Check is one deterministic assertion against an execution run.
type Check struct {
	Name     string    `json:"name"`
	Type     CheckType `json:"type"`
	Value    string    `json:"value,omitempty"`
	ExitCode *int      `json:"exit_code,omitempty"`
	Path     string    `json:"path,omitempty"`
}

// RunSpec describes one command executed against a submitted project.
type RunSpec struct {
	Name           string   `json:"name"`
	Command        string   `json:"command,omitempty"`
	Args           []string `json:"args,omitempty"`
	TimeoutSeconds int      `json:"timeout_seconds,omitempty"`
	Stdin          string   `json:"stdin,omitempty"`
	Checks         []Check  `json:"checks"`
}

// SourcePolicy constrains files accepted from a model response.
type SourcePolicy struct {
	MaxFiles                int      `json:"max_files,omitempty"`
	MaxBytes                int64    `json:"max_bytes,omitempty"`
	ForbidPackageReferences bool     `json:"forbid_package_references,omitempty"`
	ForbiddenPatterns       []string `json:"forbidden_patterns,omitempty"`
}

// Validate checks a single deterministic check definition.
func (c Check) Validate() error {
	if strings.TrimSpace(c.Name) == "" {
		return fmt.Errorf("check name is required")
	}
	if !c.Type.Valid() {
		return fmt.Errorf("check %q: unsupported type %q", c.Name, c.Type)
	}

	switch c.Type {
	case CheckExitCode:
		if c.ExitCode == nil {
			return fmt.Errorf("check %q: exit_code is required", c.Name)
		}
		if *c.ExitCode < 0 || *c.ExitCode > 255 {
			return fmt.Errorf("check %q: exit_code must be between 0 and 255", c.Name)
		}
	case CheckStdoutEquals, CheckStdoutExact, CheckStderrEquals:
		// Empty output is a valid expected value.
	case CheckStdoutContains, CheckStdoutAbsent, CheckStderrContains:
		if c.Value == "" {
			return fmt.Errorf("check %q: value is required", c.Name)
		}
	case CheckStdoutMatches:
		if c.Value == "" {
			return fmt.Errorf("check %q: value is required", c.Name)
		}
		if _, err := regexp.Compile(c.Value); err != nil {
			return fmt.Errorf("check %q: invalid regular expression: %w", c.Name, err)
		}
	case CheckFileExists:
		if err := ValidateRelativePath(c.Path); err != nil {
			return fmt.Errorf("check %q: invalid path: %w", c.Name, err)
		}
	}
	return nil
}

// Valid reports whether the check type is supported.
func (c CheckType) Valid() bool {
	switch c {
	case CheckExitCode, CheckStdoutEquals, CheckStdoutExact, CheckStdoutContains,
		CheckStdoutMatches, CheckStdoutAbsent, CheckStderrEquals,
		CheckStderrContains, CheckFileExists:
		return true
	default:
		return false
	}
}

// ValidateRelativePath rejects absolute paths, traversal, and platform-specific
// path escapes. It accepts a clean slash-separated relative path.
func ValidateRelativePath(value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("path is empty")
	}
	if strings.ContainsRune(value, '\x00') {
		return fmt.Errorf("path contains a NUL byte")
	}
	if strings.Contains(value, `\`) {
		return fmt.Errorf("path must use forward slashes")
	}
	if path.IsAbs(value) {
		return fmt.Errorf("path must be relative")
	}
	if strings.HasPrefix(value, "/") {
		return fmt.Errorf("path must be relative")
	}
	cleaned := path.Clean(value)
	if cleaned == "." || cleaned == "" {
		return fmt.Errorf("path is empty")
	}
	if cleaned != value {
		return fmt.Errorf("path must be clean: %q resolves to %q", value, cleaned)
	}
	for _, part := range strings.Split(cleaned, "/") {
		if part == ".." {
			return fmt.Errorf("path must not contain '..'")
		}
		if part == "" {
			return fmt.Errorf("path contains an empty segment")
		}
		if part == ".git" || part == ".codeprobe" {
			return fmt.Errorf("path uses reserved segment %q", part)
		}
	}
	if strings.Contains(cleaned, ":") {
		return fmt.Errorf("path must not contain a drive or stream separator")
	}
	return nil
}

// SourcePolicyCost is the number of checks used to describe the policy. It is
// not part of the acceptance totals.
func (p SourcePolicy) EffectiveMaxFiles() int {
	if p.MaxFiles > 0 {
		return p.MaxFiles
	}
	return 64
}

// EffectiveMaxBytes returns the configured total response size limit.
func (p SourcePolicy) EffectiveMaxBytes() int64 {
	if p.MaxBytes > 0 {
		return p.MaxBytes
	}
	return 4 << 20
}
