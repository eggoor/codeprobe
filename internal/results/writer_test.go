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
	if first.DirName != "2026-12-16_12-34-56Z" {
		t.Errorf("first DirName = %q, want %q", first.DirName, "2026-12-16_12-34-56Z")
	}
	if second.DirName != "2026-12-16_12-34-56.000001Z" {
		t.Errorf("second DirName = %q, want %q", second.DirName, "2026-12-16_12-34-56.000001Z")
	}
	if !strings.Contains(second.DirName, ".") {
		t.Errorf("collision directory %q does not use fractional seconds", second.DirName)
	}
	if first.Timestamp != first.Started.UTC().Format("2006-01-02T15:04:05Z") {
		t.Errorf("first Timestamp = %q, want start time at second precision", first.Timestamp)
	}
	if second.Timestamp != second.Started.UTC().Format("2006-01-02T15:04:05.000000Z") {
		t.Errorf("second Timestamp = %q, want fractional start time", second.Timestamp)
	}
	if _, err := time.Parse(time.RFC3339Nano, second.Timestamp); err != nil {
		t.Errorf("second Timestamp %q is not RFC 3339: %v", second.Timestamp, err)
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

func TestCreateRelativePathTracksCustomResultsRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "custom-results")
	started := time.Date(2026, 12, 16, 12, 34, 56, 0, time.UTC)
	run, err := Create(root, "demo-model", started)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.ToSlash(filepath.Join("custom-results", "demo-model", run.DirName))
	if run.RelativePath != want {
		t.Errorf("RelativePath = %q, want %q", run.RelativePath, want)
	}
	if got := RunTimestamp(started); got != run.DirName {
		t.Errorf("RunTimestamp() = %q, want %q", got, run.DirName)
	}
}
