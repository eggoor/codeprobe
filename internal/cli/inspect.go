package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/eggoor/codeprobe/internal/model"
	"github.com/eggoor/codeprobe/internal/task"
	"github.com/eggoor/codeprobe/internal/validator"
	"github.com/eggoor/codeprobe/internal/workspace"
)

func executeValidate(command string, args []string) error {
	flags := flag.NewFlagSet("codeprobe "+command, flag.ContinueOnError)
	flags.SetOutput(os.Stderr)

	var (
		root     string
		asJSON   bool
		taskOnly bool
	)
	flags.StringVar(&root, "root", ".", "workspace root")
	flags.BoolVar(&asJSON, "json", false, "print the report as JSON")
	flags.BoolVar(&taskOnly, "tasks-only", false, "validate only the task catalog")
	flags.Usage = func() {
		fmt.Fprintf(flags.Output(), "Usage: codeprobe %s [--root <dir>] [--json] [--tasks-only]\n", command)
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected arguments: %v", flags.Args())
	}

	ws, err := workspace.Discover(root)
	if err != nil {
		return err
	}

	if taskOnly {
		catalog, err := task.LoadCatalog(filepath.Join(ws.Root, "tasks"))
		if err != nil {
			return err
		}
		tasks := catalog.List()
		if asJSON {
			return writeJSON(tasks)
		}
		fmt.Print(validator.TaskTable(tasks))
		return nil
	}

	report, err := validator.ValidateWorkspace(ws.Root)
	if err != nil {
		return err
	}
	if asJSON {
		if err := writeJSON(report); err != nil {
			return err
		}
	} else {
		fmt.Print(validator.ReportText(report))
		if command == "enhance" && len(report.Tasks) > 0 {
			fmt.Println("\nTasks:")
			fmt.Print(validator.TaskTable(report.Tasks))
		}
	}
	if !report.Valid() {
		return fmt.Errorf("workspace validation found %d error(s)", report.Errors)
	}
	return nil
}

func executeTasks(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: codeprobe tasks <list|validate>")
	}
	switch args[0] {
	case "list":
		return executeTasksList(args[1:])
	case "validate":
		return executeTasksValidate(args[1:])
	default:
		return fmt.Errorf("unknown tasks command %q", args[0])
	}
}

func executeTasksList(args []string) error {
	flags := flag.NewFlagSet("codeprobe tasks list", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	root := flags.String("root", ".", "workspace root")
	asJSON := flags.Bool("json", false, "print tasks as JSON")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	ws, err := workspace.Discover(*root)
	if err != nil {
		return err
	}
	catalog, err := task.LoadCatalog(filepath.Join(ws.Root, "tasks"))
	if err != nil {
		return err
	}
	tasks := catalog.List()
	if *asJSON {
		return writeJSON(tasks)
	}
	fmt.Print(validator.TaskTable(tasks))
	return nil
}

func executeTasksValidate(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: codeprobe tasks validate <file>...")
	}
	failed := 0
	for _, path := range args {
		spec, err := task.ParseFile(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: invalid: %v\n", path, err)
			failed++
			continue
		}
		fmt.Printf("%s: valid (%s, %s, %d checks)\n",
			path, spec.ID, spec.Difficulty, spec.CheckCount())
	}
	if failed > 0 {
		return fmt.Errorf("%d task file(s) are invalid", failed)
	}
	return nil
}

func executeModels(args []string) error {
	if len(args) == 0 || args[0] != "list" {
		return fmt.Errorf("usage: codeprobe models list [--root <dir>]")
	}
	flags := flag.NewFlagSet("codeprobe models list", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	root := flags.String("root", ".", "workspace root")
	asJSON := flags.Bool("json", false, "print models as JSON")
	if err := flags.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	ws, err := workspace.Discover(*root)
	if err != nil {
		return err
	}
	registry, err := model.LoadRegistry(ws.Root)
	if err != nil {
		return err
	}
	models := registry.List()
	if *asJSON {
		return writeJSON(models)
	}
	fmt.Print(validator.ModelTable(models))
	return nil
}

func writeJSON(value any) error {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}
