package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func createTestWorkspace(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	for _, name := range []string{"AGENTS.md", "go.mod"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("test"), 0o600); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}

	return root
}

func TestDiscoverFromNestedDirectory(t *testing.T) {
	root := createTestWorkspace(t)
	start := filepath.Join(root, "internal", "workspace")
	if err := os.MkdirAll(start, 0o700); err != nil {
		t.Fatalf("create nested directory: %v", err)
	}

	got, err := Discover(start)
	if err != nil {
		t.Fatalf("Discover() error = %v", err)
	}
	if got.Root != root {
		t.Errorf("Discover().Root = %q, want %q", got.Root, root)
	}
	if got.InstructionsFile != filepath.Join(root, "AGENTS.md") {
		t.Errorf("Discover().InstructionsFile = %q, want %q", got.InstructionsFile, filepath.Join(root, "AGENTS.md"))
	}
}

func TestDiscoverFromFilePath(t *testing.T) {
	root := createTestWorkspace(t)
	start := filepath.Join(root, "main.go")
	if err := os.WriteFile(start, []byte("package main"), 0o600); err != nil {
		t.Fatalf("create source file: %v", err)
	}

	got, err := Discover(start)
	if err != nil {
		t.Fatalf("Discover() error = %v", err)
	}
	if got.Root != root {
		t.Errorf("Discover().Root = %q, want %q", got.Root, root)
	}
}

func TestDiscoverFailsWithoutWorkspace(t *testing.T) {
	start := t.TempDir()

	if _, err := Discover(start); err == nil {
		t.Fatal("Discover() error = nil, want an error")
	}
}

func TestDiscoverFailsForMissingStartPath(t *testing.T) {
	start := filepath.Join(t.TempDir(), "missing")

	if _, err := Discover(start); err == nil {
		t.Fatal("Discover() error = nil, want an error")
	}
}
