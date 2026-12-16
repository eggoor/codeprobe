package results

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCreateNeverOverwrites(t *testing.T) {
	root := t.TempDir()
	started := time.Date(2026, 12, 16, 12, 34, 56, 0, time.UTC)
	first, err := Create(root, "demo-model", started)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	second, err := Create(root, "demo-model", started)
	if err != nil {
		t.Fatalf("second Create() error = %v", err)
	}
	if first.Path == second.Path {
		t.Fatal("Create() reused the same directory")
	}
	if !strings.Contains(second.DirName, ".") {
		t.Errorf("collision directory %q does not use fractional seconds", second.DirName)
	}
	for _, sub := range []string{"testee", "examiner", "tasks", "raw/commands", "raw/server", "raw/model"} {
		if info, err := os.Stat(filepath.Join(second.Path, filepath.FromSlash(sub))); err != nil || !info.IsDir() {
			t.Errorf("subdirectory %s is missing", sub)
		}
	}
}

func TestResolveRejectsEscapes(t *testing.T) {
	run, err := Create(t.TempDir(), "demo-model", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := run.Resolve("../escape.json"); err == nil {
		t.Fatal("Resolve accepted a traversal path")
	}
	if _, err := run.Resolve("/absolute.json"); err == nil {
		t.Fatal("Resolve accepted an absolute path")
	}
}

func TestWriteJSONRoundTrip(t *testing.T) {
	run, err := Create(t.TempDir(), "demo-model", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := run.WriteJSON("testee/environment.json", map[string]any{"ok": true}); err != nil {
		t.Fatalf("WriteJSON() error = %v", err)
	}
	data, err := os.ReadFile(filepath.Join(run.Path, "testee", "environment.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"ok": true`) {
		t.Fatalf("unexpected JSON: %s", data)
	}
}
