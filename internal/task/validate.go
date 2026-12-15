package task

import (
	"errors"
	"fmt"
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

	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}
