package workspace

import (
	"fmt"
	"os"
	"path/filepath"
)

// Workspace represents a discovered CodeProbe project.
type Workspace struct {
	Root             string
	InstructionsFile string
}

// Discover searches start and its parent directories for the CodeProbe root.
//
// A valid root must contain both AGENTS.md and go.mod.
// If start is empty, the current working directory is used.
func Discover(start string) (Workspace, error) {
	if start == "" {
		var err error
		start, err = os.Getwd()
		if err != nil {
			return Workspace{}, fmt.Errorf("get working directory: %w", err)
		}
	}

	current, err := filepath.Abs(start)
	if err != nil {
		return Workspace{}, fmt.Errorf("resolve starting directory: %w", err)
	}

	info, err := os.Stat(current)
	if err != nil {
		return Workspace{}, fmt.Errorf("inspect starting path: %w", err)
	}

	if !info.IsDir() {
		current = filepath.Dir(current)
	}

	for {
		agentsFile := filepath.Join(current, "AGENTS.md")
		goModFile := filepath.Join(current, "go.mod")

		agentsInfo, agentsErr := os.Stat(agentsFile)
		_, goModErr := os.Stat(goModFile)

		if agentsErr == nil && agentsInfo.Mode().IsRegular() && goModErr == nil {
			return Workspace{
				Root:             current,
				InstructionsFile: agentsFile,
			}, nil
		}

		parent := filepath.Dir(current)
		if parent == current {
			break
		}

		current = parent
	}

	return Workspace{}, fmt.Errorf(
		"CodeProbe workspace not found from %q: no ancestor contains both AGENTS.md and go.mod",
		start,
	)
}
