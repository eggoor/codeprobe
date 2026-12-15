package task

import "testing"

func TestCatalogRegisterAndGet(t *testing.T) {
	catalog := NewCatalog()
	want := validCatalogTask()

	if err := catalog.Register(want); err != nil {
		t.Fatal(err)
	}

	got, ok := catalog.Get(want.ID)
	if !ok {
		t.Fatal("registered task not found")
	}
	if got.ID != want.ID || got.Title != want.Title {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestCatalogRejectsInvalidTask(t *testing.T) {
	catalog := NewCatalog()
	if err := catalog.Register(Task{}); err == nil {
		t.Fatal("expected validation error")
	}
}

func TestCatalogRejectsDuplicateID(t *testing.T) {
	catalog := NewCatalog()
	task := validCatalogTask()

	if err := catalog.Register(task); err != nil {
		t.Fatal(err)
	}
	if err := catalog.Register(task); err == nil {
		t.Fatal("expected duplicate ID error")
	}
}

func TestCatalogListSorted(t *testing.T) {
	catalog := NewCatalog()
	for _, id := range []string{"task-003", "task-001", "task-002"} {
		task := validCatalogTask()
		task.ID = id
		if err := catalog.Register(task); err != nil {
			t.Fatal(err)
		}
	}

	got := catalog.List()
	if len(got) != 3 {
		t.Fatalf("got %d tasks, want 3", len(got))
	}
	for i, want := range []string{"task-001", "task-002", "task-003"} {
		if got[i].ID != want {
			t.Errorf("task %d: got %q, want %q", i, got[i].ID, want)
		}
	}
}

func TestCatalogGetMissingTask(t *testing.T) {
	if _, ok := NewCatalog().Get("missing"); ok {
		t.Fatal("unexpectedly found missing task")
	}
}

func validCatalogTask() Task {
	return Task{
		ID:                 "task-001",
		Title:              "Hello World",
		Difficulty:         DifficultyEasy,
		Language:           "csharp",
		Description:        "Print Hello World",
		Requirements:       []string{"Print the exact greeting"},
		AcceptanceCriteria: []string{"Output matches expected text"},
		TimeoutSeconds:     30,
	}
}
