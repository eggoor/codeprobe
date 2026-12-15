package workspace

import (
	"fmt"
	"os"
	"path/filepath"
)

var requiredDirectories = []string{
	"cmd/codeprobe",
	"internal",
	"models",
	"tasks",
	"results",
}

// Validate checks that a discovered workspace has the required project files
// and directories.
func Validate(w Workspace) error {
	if w.Root == "" {
		return fmt.Errorf("workspace root is empty")
	}

	requiredFiles := []string{"AGENTS.md", "go.mod"}
	for _, name := range requiredFiles {
		path := filepath.Join(w.Root, name)
		info, err := os.Stat(path)
		if err != nil {
			if os.IsNotExist(err) {
				return fmt.Errorf("required file %q is missing", name)
			}
			return fmt.Errorf("inspect required file %q: %w", name, err)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("required path %q is not a regular file", name)
		}
	}

	for _, name := range requiredDirectories {
		path := filepath.Join(w.Root, name)
		info, err := os.Stat(path)
		if err != nil {
			if os.IsNotExist(err) {
				return fmt.Errorf("required directory %q is missing", name)
			}
			return fmt.Errorf("inspect required directory %q: %w", name, err)
		}
		if !info.IsDir() {
			return fmt.Errorf("required path %q is not a directory", name)
		}
	}

	return nil
}
