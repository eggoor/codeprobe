package examiner

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/eggoor/codeprobe/internal/stack/builtin"
	"github.com/eggoor/codeprobe/internal/task"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func loadRepoCatalog(t *testing.T) *task.Catalog {
	t.Helper()
	catalog, err := task.LoadCatalog(filepath.Join(repoRoot(t), "tasks"))
	if err != nil {
		t.Fatalf("load task catalog: %v", err)
	}
	return catalog
}

func solutionDir(taskID, stackID string) string {
	return filepath.Join("testdata", "solutions", taskID, stackID)
}

func TestEveryTaskHasReferenceSolutions(t *testing.T) {
	catalog := loadRepoCatalog(t)
	registry, err := builtin.Registry()
	if err != nil {
		t.Fatalf("builtin registry: %v", err)
	}

	knownTasks := make(map[string]bool)
	for _, spec := range catalog.List() {
		knownTasks[spec.ID] = true
		for _, adapter := range registry.List() {
			stackID := string(adapter.Info().StackID)
			if !spec.SupportsStack(stackID) {
				continue
			}
			dir := solutionDir(spec.ID, stackID)
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatalf("missing reference solution for task %s stack %s: %v", spec.ID, stackID, err)
			}
			if len(entries) == 0 {
				t.Fatalf("reference solution directory is empty for task %s stack %s", spec.ID, stackID)
			}
		}
	}

	solutionRoot := filepath.Join("testdata", "solutions")
	entries, err := os.ReadDir(solutionRoot)
	if err != nil {
		t.Fatalf("read solutions root: %v", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if !knownTasks[entry.Name()] {
			t.Fatalf("solution directory exists for unknown task %q", entry.Name())
		}
	}
}
