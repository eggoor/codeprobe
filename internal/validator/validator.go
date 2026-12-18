package validator

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/eggoor/codeprobe/internal/model"
	"github.com/eggoor/codeprobe/internal/stack"
	"github.com/eggoor/codeprobe/internal/stack/builtin"
	"github.com/eggoor/codeprobe/internal/task"
	"github.com/eggoor/codeprobe/internal/workspace"
)

// Issue is one validation finding.
type Issue struct {
	Level   string `json:"level"`
	Message string `json:"message"`
	Path    string `json:"path,omitempty"`
}

// Report summarizes a workspace, task catalog, and model registry check.
type Report struct {
	Root       string        `json:"root"`
	Tasks      []task.Task   `json:"-"`
	Models     []model.Model `json:"-"`
	TaskCount  int           `json:"task_count"`
	ModelCount int           `json:"model_count"`
	Checks     int           `json:"acceptance_checks"`
	Issues     []Issue       `json:"issues"`
	Errors     int           `json:"errors"`
	Warnings   int           `json:"warnings"`
}

// Valid reports whether no error-level issues were found.
func (r Report) Valid() bool { return r.Errors == 0 }

// ValidateWorkspace validates the workspace layout, the task catalog, and the
// model registry. Warnings do not make the workspace invalid.
func ValidateWorkspace(root string) (Report, error) {
	if strings.TrimSpace(root) == "" {
		return Report{}, fmt.Errorf("workspace root is required")
	}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return Report{}, fmt.Errorf("resolve workspace root: %w", err)
	}
	report := Report{Root: absolute}

	add := func(level, path, format string, args ...any) {
		report.Issues = append(report.Issues, Issue{
			Level:   level,
			Message: fmt.Sprintf(format, args...),
			Path:    path,
		})
		switch level {
		case "error":
			report.Errors++
		case "warning":
			report.Warnings++
		}
	}

	ws, err := workspace.Discover(absolute)
	if err != nil {
		add("error", absolute, "%v", err)
		return report, nil
	}
	if ws.Root != absolute {
		add("warning", absolute, "workspace root resolves to %s", ws.Root)
	}
	if err := workspace.Validate(ws); err != nil {
		add("error", ws.Root, "%v", err)
	}

	stackRegistry, stackErr := builtin.Registry()
	if stackErr != nil {
		add("error", ws.Root, "load built-in stacks: %v", stackErr)
	}

	catalog, err := task.LoadCatalog(filepath.Join(ws.Root, "tasks"))
	if err != nil {
		add("error", filepath.Join(ws.Root, "tasks"), "%v", err)
	} else {
		report.Tasks = catalog.List()
		report.TaskCount = len(report.Tasks)
		for _, spec := range report.Tasks {
			report.Checks += spec.CheckCount()
			for _, issue := range validateTask(spec, stackRegistry) {
				add(issue.Level, spec.SourcePath, "%s: %s", spec.ID, issue.Message)
			}
		}
	}

	registry, err := model.LoadRegistry(ws.Root)
	if err != nil {
		add("error", filepath.Join(ws.Root, "models"), "%v", err)
	} else {
		report.Models = registry.List()
		report.ModelCount = len(report.Models)
		if report.ModelCount == 0 {
			add("warning", filepath.Join(ws.Root, "models"), "no model directories are registered")
		}
		for _, registered := range report.Models {
			if registered.BaseURL == "" {
				add("warning", registered.Directory, "model %q has no inference endpoint; create models/url.txt or set base_url in model.json", registered.Name)
			}
		}
	}

	resultsDir := filepath.Join(ws.Root, "results")
	entries, err := os.ReadDir(resultsDir)
	if err != nil {
		add("error", resultsDir, "read results directory: %v", err)
	} else {
		var loose []string
		for _, entry := range entries {
			if entry.Name() == ".gitkeep" {
				continue
			}
			if !entry.IsDir() {
				loose = append(loose, entry.Name())
			}
		}
		if len(loose) > 0 {
			sort.Strings(loose)
			add("warning", resultsDir, "loose files in results/: %s", strings.Join(loose, ", "))
		}
	}

	return report, nil
}

func validateTask(spec task.Task, registry *stack.Registry) []Issue {
	var issues []Issue
	if spec.CheckCount() == 0 {
		issues = append(issues, Issue{Level: "error", Message: "task defines no acceptance checks"})
	}
	for _, run := range spec.Runs {
		if len(run.Checks) == 0 {
			issues = append(issues, Issue{
				Level:   "error",
				Message: fmt.Sprintf("run %q has no checks", run.Name),
			})
		}
		seen := make(map[string]bool, len(run.Checks))
		for _, check := range run.Checks {
			if seen[check.Name] {
				issues = append(issues, Issue{
					Level:   "error",
					Message: fmt.Sprintf("run %q has duplicate check name %q", run.Name, check.Name),
				})
			}
			seen[check.Name] = true
		}
	}
	if registry != nil {
		if id := strings.TrimSpace(spec.StackID); id != "" && id != task.StackAuto {
			if _, ok := registry.Get(stack.ID(id)); ok {
				// Valid canonical stack ID
			} else if canonID, _ := registry.CanonicalID(id); canonID != "" {
				// It's an alias, not a canonical ID
				issues = append(issues, Issue{
					Level:   "error",
					Message: fmt.Sprintf("stack_id %q is an alias; use the canonical ID %q", id, canonID),
				})
			} else {
				// Not a registered stack at all
				issues = append(issues, Issue{Level: "error", Message: fmt.Sprintf("stack_id %q is not a registered stack", id)})
			}
		}
		// Visit starter-file stacks in sorted order for stable output
		stackIDs := make([]string, 0, len(spec.StarterFiles))
		for stackID := range spec.StarterFiles {
			stackIDs = append(stackIDs, stackID)
		}
		sort.Strings(stackIDs)
		for _, stackID := range stackIDs {
			if _, ok := registry.Get(stack.ID(stackID)); ok {
				// Valid canonical stack ID
			} else if canonID, _ := registry.CanonicalID(stackID); canonID != "" {
				// It's an alias, not a canonical ID
				issues = append(issues, Issue{
					Level:   "error",
					Message: fmt.Sprintf("starter files stack %q is an alias; use the canonical ID %q", stackID, canonID),
				})
			} else {
				// Not a registered stack at all
				issues = append(issues, Issue{Level: "error", Message: fmt.Sprintf("starter files stack %q is not a registered stack", stackID)})
			}
		}
	}
	if spec.SourcePolicy.MaxFiles > 64 {
		issues = append(issues, Issue{
			Level:   "warning",
			Message: fmt.Sprintf("source policy allows %d files; large submissions slow evaluation", spec.SourcePolicy.MaxFiles),
		})
	}
	if spec.SourcePolicy.MaxBytes > 8<<20 {
		issues = append(issues, Issue{
			Level:   "warning",
			Message: fmt.Sprintf("source policy allows %d bytes; large submissions slow evaluation", spec.SourcePolicy.MaxBytes),
		})
	}
	if len(spec.EvaluationProfile) == 0 {
		issues = append(issues, Issue{
			Level:   "warning",
			Message: "task has no evaluation profile; the default profile will be used",
		})
	}
	return issues
}

// TaskTable renders the catalog as plain text ordered by difficulty.
func TaskTable(tasks []task.Task) string {
	var builder strings.Builder
	builder.WriteString("ID\tDifficulty\tStack\tChecks\tTimeout\tTitle\n")
	sorted := append([]task.Task(nil), tasks...)
	sort.SliceStable(sorted, func(i, j int) bool {
		left := sorted[i].Difficulty.Rank()
		right := sorted[j].Difficulty.Rank()
		if left != right {
			return left < right
		}
		return sorted[i].ID < sorted[j].ID
	})
	for _, spec := range sorted {
		stackLabel := strings.TrimSpace(spec.StackID)
		if stackLabel == "" || stackLabel == task.StackAuto {
			stackLabel = "any"
		}
		builder.WriteString(fmt.Sprintf("%s\t%s\t%s\t%d\t%ds\t%s\n",
			spec.ID, spec.Difficulty, stackLabel, spec.CheckCount(), spec.TimeoutSeconds, spec.Title))
	}
	return builder.String()
}

// ModelTable renders registered models as plain text.
func ModelTable(models []model.Model) string {
	var builder strings.Builder
	builder.WriteString("NAME\tMODEL_ID\tPROVIDER\tENDPOINT\n")
	for _, registered := range models {
		endpoint := registered.BaseURL
		if endpoint == "" {
			endpoint = "(unset)"
		}
		builder.WriteString(fmt.Sprintf("%s\t%s\t%s\t%s\n",
			registered.Name, registered.ModelID, registered.Provider, endpoint))
	}
	return builder.String()
}

// ReportText renders a validation report for humans.
func ReportText(report Report) string {
	var builder strings.Builder
	builder.WriteString(fmt.Sprintf("workspace: %s\n", report.Root))
	builder.WriteString(fmt.Sprintf("tasks: %d (%d acceptance checks)\n", report.TaskCount, report.Checks))
	builder.WriteString(fmt.Sprintf("models: %d\n", report.ModelCount))
	builder.WriteString(fmt.Sprintf("errors: %d, warnings: %d\n", report.Errors, report.Warnings))
	for _, issue := range report.Issues {
		location := issue.Path
		if location != "" {
			location = " (" + location + ")"
		}
		builder.WriteString(fmt.Sprintf("\n[%s] %s%s", issue.Level, issue.Message, location))
	}
	builder.WriteString("\n")
	return builder.String()
}
