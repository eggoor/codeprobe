package task

import "strings"

// StackAuto selects automatic stack resolution. It is a selection mode, not a
// canonical stack ID.
const StackAuto = "auto"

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

// StackRequirements declares optional task-level requirements for stack
// components. Values are opaque strings interpreted by stack adapters; the
// task package does not hardcode stack component names or versions. These
// declarations are task requirements only and must never be used as project
// stack-detection evidence.
type StackRequirements struct {
	Language  string `json:"language,omitempty"`
	Framework string `json:"framework,omitempty"`
	Runtime   string `json:"runtime,omitempty"`
}

// StarterFile is a per-stack file seeded into a submission before the model
// starts working.
type StarterFile struct {
	Path     string `json:"path"`
	Language string `json:"language"`
	Content  string `json:"content"`
}

// Task defines a language-neutral benchmark task.
type Task struct {
	ID                 string                   `json:"id"`
	Title              string                   `json:"title"`
	Difficulty         Difficulty               `json:"difficulty"`
	Language           string                   `json:"language"`
	StackID            string                   `json:"stack_id,omitempty"`
	StackRequirements  *StackRequirements       `json:"stack_requirements,omitempty"`
	Description        string                   `json:"description"`
	Requirements       []string                 `json:"requirements"`
	AcceptanceCriteria []string                 `json:"acceptance_criteria"`
	Prompt             string                   `json:"prompt,omitempty"`
	BuildCommand       string                   `json:"build_command,omitempty"`
	TestCommand        string                   `json:"test_command,omitempty"`
	TimeoutSeconds     int                      `json:"timeout_seconds"`
	Constraints        []string                 `json:"constraints,omitempty"`
	EvaluationProfile  string                   `json:"evaluation_profile,omitempty"`
	Runs               []RunSpec                `json:"runs,omitempty"`
	StarterFiles       map[string][]StarterFile `json:"starter_files,omitempty"`
	SourcePolicy       SourcePolicy             `json:"source_policy,omitempty"`

	// SourcePath is the task definition file. It is intentionally not
	// serialized into result artifacts because it is host-specific.
	SourcePath string `json:"-"`
}

// EffectiveStackID returns the stack selection value for this task. An empty
// StackID means automatic stack selection, preserving compatibility with
// tasks serialized before stack-aware task definitions existed.
func (t Task) EffectiveStackID() string {
	id := strings.TrimSpace(t.StackID)
	if id == "" {
		return StackAuto
	}
	return id
}

// SupportsStack reports whether the task can run against the given stack ID.
// Tasks with starter files only support stacks that have starter files.
func (t Task) SupportsStack(id string) bool {
	effective := t.EffectiveStackID()
	if effective != StackAuto && effective != id {
		return false
	}
	if len(t.StarterFiles) == 0 {
		return true
	}
	_, ok := t.StarterFiles[id]
	return ok
}

// StarterFilesFor returns the starter files declared for a stack ID.
func (t Task) StarterFilesFor(id string) []StarterFile {
	return t.StarterFiles[id]
}

// Valid reports whether the difficulty is supported.
func (d Difficulty) Valid() bool {
	return d.Rank() >= 0
}
