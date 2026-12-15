package task

import (
	"strings"
	"testing"
)

func validTaskForValidation() Task {
	return Task{
		ID:                 "task-001",
		Title:              "Hello World",
		Difficulty:         DifficultyEasy,
		Language:           "csharp",
		Description:        "Print Hello World",
		Requirements:       []string{"Print the exact greeting"},
		AcceptanceCriteria: []string{"Output matches expected text"},
		TimeoutSeconds:     30,
	}
}

func TestValidateAcceptsValidTask(t *testing.T) {
	if err := Validate(validTaskForValidation()); err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}
}

func TestValidateRejectsInvalidTask(t *testing.T) {
	tests := []struct {
		name   string
		modify func(*Task)
		want   string
	}{
		{"missing ID", func(task *Task) { task.ID = "" }, "task ID"},
		{"missing title", func(task *Task) { task.Title = "" }, "task title"},
		{"invalid difficulty", func(task *Task) { task.Difficulty = "unknown" }, "difficulty"},
		{"missing language", func(task *Task) { task.Language = "" }, "language"},
		{"missing description", func(task *Task) { task.Description = "" }, "description"},
		{"missing requirements", func(task *Task) { task.Requirements = nil }, "requirement"},
		{"missing acceptance criteria", func(task *Task) { task.AcceptanceCriteria = nil }, "acceptance criterion"},
		{"zero timeout", func(task *Task) { task.TimeoutSeconds = 0 }, "timeout"},
		{"negative timeout", func(task *Task) { task.TimeoutSeconds = -1 }, "timeout"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			task := validTaskForValidation()
			test.modify(&task)
			err := Validate(task)
			if err == nil {
				t.Fatal("expected validation error")
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Errorf("error %q does not contain %q", err, test.want)
			}
		})
	}
}

func TestValidateReportsMultipleProblems(t *testing.T) {
	err := Validate(Task{})
	if err == nil {
		t.Fatal("expected validation error")
	}
	if !strings.Contains(err.Error(), "task ID") ||
		!strings.Contains(err.Error(), "timeout") {
		t.Errorf("expected multiple validation problems, got %q", err)
	}
}
