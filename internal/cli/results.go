package cli

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/eggoor/codeprobe/internal/results"
	"github.com/eggoor/codeprobe/internal/workspace"
)

func executeResults(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: codeprobe results <list|latest|validate|compare|leaderboard>")
	}
	switch args[0] {
	case "list":
		return executeResultsList(args[1:])
	case "latest":
		return executeResultsLatest(args[1:])
	case "validate":
		return executeResultsValidate(args[1:])
	case "compare":
		return executeResultsCompare(args[1:])
	case "leaderboard":
		return executeResultsLeaderboard(args[1:])
	default:
		return fmt.Errorf("unknown results command %q", args[0])
	}
}

func modelResultsDir(root, modelName string) (string, error) {
	ws, err := workspace.Discover(root)
	if err != nil {
		return "", err
	}
	if modelName == "" {
		return "", fmt.Errorf("model name is required")
	}
	return filepath.Join(ws.Root, "results", modelName), nil
}

func executeResultsList(args []string) error {
	flags := flag.NewFlagSet("codeprobe results list", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	root := flags.String("root", ".", "workspace root")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() != 1 {
		return fmt.Errorf("usage: codeprobe results list <model>")
	}
	directory, err := modelResultsDir(*root, flags.Arg(0))
	if err != nil {
		return err
	}
	paths, err := results.ListRunPaths(directory)
	if err != nil {
		return err
	}
	for _, path := range paths {
		fmt.Println(path)
	}
	return nil
}

func executeResultsLatest(args []string) error {
	flags := flag.NewFlagSet("codeprobe results latest", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	root := flags.String("root", ".", "workspace root")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() != 1 {
		return fmt.Errorf("usage: codeprobe results latest <model>")
	}
	directory, err := modelResultsDir(*root, flags.Arg(0))
	if err != nil {
		return err
	}
	path, err := results.LatestRun(directory)
	if err != nil {
		return err
	}
	fmt.Println(path)
	return nil
}

func executeResultsValidate(args []string) error {
	flags := flag.NewFlagSet("codeprobe results validate", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	asJSON := flags.Bool("json", false, "print validation reports as JSON")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() == 0 {
		return fmt.Errorf("usage: codeprobe results validate <path>...")
	}

	var reports []results.ValidationReport
	for _, path := range flags.Args() {
		if hasRunRecord(path) {
			reports = append(reports, results.ValidateRun(path))
			continue
		}
		reports = append(reports, results.ValidateModelDir(path)...)
	}
	if *asJSON {
		if err := writeJSON(reports); err != nil {
			return err
		}
	} else {
		for _, report := range reports {
			status := "valid"
			if !report.Valid {
				status = "invalid"
			}
			fmt.Printf("%s: %s\n", report.Path, status)
			for _, message := range report.Errors {
				fmt.Printf("  error: %s\n", message)
			}
			for _, message := range report.Warnings {
				fmt.Printf("  warning: %s\n", message)
			}
		}
	}
	invalid := 0
	for _, report := range reports {
		if !report.Valid {
			invalid++
		}
	}
	if invalid > 0 {
		return fmt.Errorf("%d run(s) are invalid", invalid)
	}
	return nil
}

func executeResultsCompare(args []string) error {
	flags := flag.NewFlagSet("codeprobe results compare", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	root := flags.String("root", ".", "workspace root")
	modelName := flags.String("model", "", "compare every run for a model")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}

	var paths []string
	if *modelName != "" {
		directory, err := modelResultsDir(*root, *modelName)
		if err != nil {
			return err
		}
		list, err := results.ListRunPaths(directory)
		if err != nil {
			return err
		}
		paths = list
	} else {
		paths = flags.Args()
	}
	if len(paths) == 0 {
		return fmt.Errorf("usage: codeprobe results compare <path>... or --model <name>")
	}
	runs, err := results.Compare(paths)
	if err != nil {
		return err
	}
	fmt.Print(results.ComparisonTable(runs))
	return nil
}

func executeResultsLeaderboard(args []string) error {
	flags := flag.NewFlagSet("codeprobe results leaderboard", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	root := flags.String("root", ".", "workspace root")
	resultsRoot := flags.String("results-root", "", "results directory (default: <root>/results)")
	stack := flags.String("stack", "", "only show one stack ID")
	asJSON := flags.Bool("json", false, "print the leaderboard as JSON")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("usage: codeprobe results leaderboard [--root .] [--results-root path] [--stack id] [--json]")
	}
	ws, err := workspace.Discover(*root)
	if err != nil {
		return err
	}
	directory := *resultsRoot
	if directory == "" {
		directory = filepath.Join(ws.Root, "results")
	} else if !filepath.IsAbs(directory) {
		directory = filepath.Join(ws.Root, directory)
	}
	runs, warnings, err := results.LoadAllRuns(directory)
	if err != nil {
		return err
	}
	for _, warning := range warnings {
		fmt.Fprintf(os.Stderr, "warning: %s\n", warning)
	}
	leaderboard := results.BuildLeaderboard(runs, results.LeaderboardFilter{Stack: *stack})
	if *asJSON {
		return writeJSON(leaderboard)
	}
	fmt.Print(results.RenderLeaderboard(leaderboard))
	return nil
}

func hasRunRecord(path string) bool {
	info, err := os.Stat(filepath.Join(path, "run.json"))
	return err == nil && info.Mode().IsRegular()
}
