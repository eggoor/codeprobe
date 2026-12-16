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

// Weight returns the scoring weight for a difficulty.
func (d Difficulty) Weight() int {
	switch d {
	case DifficultyTrivial:
		return 1
	case DifficultyEasy:
		return 2
	case DifficultyEasyMedium:
		return 3
	case DifficultyMedium:
		return 4
	case DifficultyMediumHard:
		return 6
	case DifficultyHard:
		return 8
	case DifficultyExpert:
		return 10
	default:
		return 0
	}
}

// Rank returns the ordered position of a difficulty from easiest to hardest.
// Unknown difficulties return -1.
func (d Difficulty) Rank() int {
	switch d {
	case DifficultyTrivial:
		return 0
	case DifficultyEasy:
		return 1
	case DifficultyEasyMedium:
		return 2
	case DifficultyMedium:
		return 3
	case DifficultyMediumHard:
		return 4
	case DifficultyHard:
		return 5
	case DifficultyExpert:
		return 6
	default:
		return -1
	}
}

// Task defines a language-neutral benchmark task.
type Task struct {
	ID                 string       `json:"id"`
	Title              string       `json:"title"`
	Difficulty         Difficulty   `json:"difficulty"`
	Language           string       `json:"language"`
	Description        string       `json:"description"`
	Requirements       []string     `json:"requirements"`
	AcceptanceCriteria []string     `json:"acceptance_criteria"`
	Prompt             string       `json:"prompt,omitempty"`
	BuildCommand       string       `json:"build_command,omitempty"`
	TestCommand        string       `json:"test_command,omitempty"`
	TimeoutSeconds     int          `json:"timeout_seconds"`
	Constraints        []string     `json:"constraints,omitempty"`
	EvaluationProfile  string       `json:"evaluation_profile,omitempty"`
	Runs               []RunSpec    `json:"runs,omitempty"`
	SourcePolicy       SourcePolicy `json:"source_policy,omitempty"`

	// SourcePath is the task definition file. It is intentionally not
	// serialized into result artifacts because it is host-specific.
	SourcePath string `json:"-"`
}

// Valid reports whether the difficulty is supported.
func (d Difficulty) Valid() bool {
	return d.Rank() >= 0
}
