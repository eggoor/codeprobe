package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func validWorkspace(t *testing.T) Workspace {
	t.Helper()

	root := t.TempDir()
	for _, name := range []string{"AGENTS.md", "go.mod"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("test"), 0o600); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}
	for _, name := range requiredDirectories {
		if err := os.MkdirAll(filepath.Join(root, name), 0o700); err != nil {
			t.Fatalf("create directory %s: %v", name, err)
		}
	}

	return Workspace{
		Root:             root,
		InstructionsFile: filepath.Join(root, "AGENTS.md"),
	}
}

func TestValidateAcceptsCompleteWorkspace(t *testing.T) {
	if err := Validate(validWorkspace(t)); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

func TestValidateRejectsMissingDirectory(t *testing.T) {
	ws := validWorkspace(t)
	if err := os.RemoveAll(filepath.Join(ws.Root, "tasks")); err != nil {
		t.Fatalf("remove tasks directory: %v", err)
	}

	if err := Validate(ws); err == nil {
		t.Fatal("Validate() error = nil, want an error")
	}
}

func TestValidateRejectsEmptyRoot(t *testing.T) {
	ws := validWorkspace(t)
	ws.Root = ""

	if err := Validate(ws); err == nil {
		t.Fatal("Validate() error = nil, want an error")
	}
}
