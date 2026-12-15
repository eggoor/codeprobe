package task

// Difficulty represents a benchmark task's difficulty level.
type Difficulty string

const (
	DifficultyTrivial    Difficulty = "trivial"
	DifficultyEasy       Difficulty = "easy"
	DifficultyEasyMedium Difficulty = "easy-medium"
	DifficultyMedium     Difficulty = "medium"
	DifficultyMediumHard Difficulty = "medium-hard"
	DifficultyHard       Difficulty = "hard"
	DifficultyExpert     Difficulty = "expert"
)

// Task defines a language-neutral benchmark task.
type Task struct {
	ID                 string     `json:"id"`
	Title              string     `json:"title"`
	Difficulty         Difficulty `json:"difficulty"`
	Language           string     `json:"language"`
	Description        string     `json:"description"`
	Requirements       []string   `json:"requirements"`
	AcceptanceCriteria []string   `json:"acceptance_criteria"`
	BuildCommand       string     `json:"build_command,omitempty"`
	TestCommand        string     `json:"test_command,omitempty"`
	TimeoutSeconds     int        `json:"timeout_seconds"`
	Constraints        []string   `json:"constraints,omitempty"`
	EvaluationProfile  string     `json:"evaluation_profile,omitempty"`
}

// Valid reports whether the difficulty is supported.
func (d Difficulty) Valid() bool {
	switch d {
	case DifficultyTrivial, DifficultyEasy, DifficultyEasyMedium,
		DifficultyMedium, DifficultyMediumHard, DifficultyHard,
		DifficultyExpert:
		return true
	default:
		return false
	}
}
