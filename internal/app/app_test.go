package app

import (
	"os"
	"path/filepath"
	"testing"
)

func createAppWorkspace(t *testing.T) string {
	t.Helper()

	root := t.TempDir()

	for _, name := range []string{"AGENTS.md", "go.mod"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("test"), 0o600); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}

	for _, name := range []string{
		"cmd/codeprobe",
		"internal/app",
		"internal/cli",
		"internal/workspace",
		"internal/validator",
		"internal/examiner",
		"internal/model",
		"internal/task",
		"internal/inference",
		"internal/execution",
		"internal/metadata",
		"internal/measurement",
		"internal/scoring",
		"internal/results",
		"models",
		"tasks",
		"results",
	} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o700); err != nil {
			t.Fatalf("create directory %s: %v", name, err)
		}
	}

	return root
}

func TestRunWithSupportedRoles(t *testing.T) {
	root := createAppWorkspace(t)

	originalDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("get working directory: %v", err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatalf("change working directory: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(originalDir); err != nil {
			t.Errorf("restore working directory: %v", err)
		}
	})

	for _, role := range []Role{RoleEnhancer, RoleExaminer} {
		t.Run(string(role), func(t *testing.T) {
			if err := Run(role); err != nil {
				t.Fatalf("Run(%q) error = %v", role, err)
			}
		})
	}
}
