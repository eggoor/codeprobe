package task

import (
	"fmt"
	"sort"
)

// Catalog stores benchmark tasks indexed by their stable IDs.
type Catalog struct {
	tasks map[string]Task
}

// NewCatalog creates an empty task catalog.
func NewCatalog() *Catalog {
	return &Catalog{tasks: make(map[string]Task)}
}

// Register validates and adds a task to the catalog.
func (c *Catalog) Register(task Task) error {
	if err := Validate(task); err != nil {
		return fmt.Errorf("invalid task: %w", err)
	}
	if c.tasks == nil {
		c.tasks = make(map[string]Task)
	}
	if _, exists := c.tasks[task.ID]; exists {
		return fmt.Errorf("task %q is already registered", task.ID)
	}
	c.tasks[task.ID] = task
	return nil
}

// Get retrieves a task by its stable ID.
func (c *Catalog) Get(id string) (Task, bool) {
	task, ok := c.tasks[id]
	return task, ok
}

// List returns all tasks ordered by their IDs.
func (c *Catalog) List() []Task {
	tasks := make([]Task, 0, len(c.tasks))
	for _, task := range c.tasks {
		tasks = append(tasks, task)
	}
	sort.Slice(tasks, func(i, j int) bool {
		return tasks[i].ID < tasks[j].ID
	})
	return tasks
}
