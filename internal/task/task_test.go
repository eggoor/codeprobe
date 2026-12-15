package task

import (
	"encoding/json"
	"testing"
)

func TestDifficultyValid(t *testing.T) {
	tests := []struct {
		difficulty Difficulty
		want       bool
	}{
		{DifficultyTrivial, true},
		{DifficultyEasy, true},
		{DifficultyEasyMedium, true},
		{DifficultyMedium, true},
		{DifficultyMediumHard, true},
		{DifficultyHard, true},
		{DifficultyExpert, true},
		{Difficulty("unknown"), false},
		{Difficulty(""), false},
	}

	for _, test := range tests {
		if got := test.difficulty.Valid(); got != test.want {
			t.Errorf("Difficulty(%q).Valid() = %v, want %v", test.difficulty, got, test.want)
		}
	}
}

func TestTaskJSON(t *testing.T) {
	task := Task{
		ID:                 "task-001",
		Title:              "Hello World",
		Difficulty:         DifficultyEasy,
		Language:           "csharp",
		Description:        "Print Hello World",
		Requirements:       []string{"Print the exact greeting"},
		AcceptanceCriteria: []string{"Output matches expected text"},
		TimeoutSeconds:     30,
	}

	data, err := json.Marshal(task)
	if err != nil {
		t.Fatal(err)
	}

	var decoded Task
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.ID != task.ID || decoded.Difficulty != task.Difficulty ||
		decoded.TimeoutSeconds != task.TimeoutSeconds {
		t.Errorf("round-trip mismatch: got %+v, want %+v", decoded, task)
	}
}
