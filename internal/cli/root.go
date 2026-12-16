package cli

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/eggoor/codeprobe/internal/app"
)

// Execute parses command-line arguments and starts CodeProbe.
func Execute() error {
	return ExecuteArgs(os.Args[1:])
}

// ExecuteArgs dispatches subcommands while keeping the original --role
// entrypoint working.
func ExecuteArgs(args []string) error {
	if len(args) == 0 {
		return executeLegacy(args)
	}
	if strings.HasPrefix(args[0], "-") {
		return executeLegacy(args)
	}

	switch args[0] {
	case "run", "examine":
		return executeRun(args[1:])
	case "enhance", "validate":
		return executeValidate(args[0], args[1:])
	case "tasks":
		return executeTasks(args[1:])
	case "models":
		return executeModels(args[1:])
	case "results":
		return executeResults(args[1:])
	case "version":
		return executeVersion(args[1:])
	case "help", "--help", "-h":
		printUsage(os.Stdout)
		return nil
	default:
		return fmt.Errorf("unknown command %q (run 'codeprobe help')", args[0])
	}
}

func executeLegacy(args []string) error {
	flags := flag.NewFlagSet("codeprobe", flag.ContinueOnError)
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Usage: codeprobe --role <enhancer|examiner>")
		flags.PrintDefaults()
	}
	roleValue := RegisterRoleFlag(flags)
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected arguments: %v", flags.Args())
	}
	if *roleValue == "" {
		return fmt.Errorf("missing required --role flag (enhancer or examiner)")
	}
	role, err := ParseRoleFlag(*roleValue)
	if err != nil {
		return err
	}
	return app.Run(role)
}

func printUsage(output *os.File) {
	fmt.Fprintln(output, `CodeProbe benchmarks AI coding models with reproducible artifacts.

Usage:
  codeprobe run --model <name> [flags]     run the benchmark for one model
  codeprobe examine --model <name>         alias for run
  codeprobe validate [--root <dir>]        validate workspace, tasks and models
  codeprobe enhance [--root <dir>]         alias for validate
  codeprobe tasks list [--root <dir>]      list benchmark tasks
  codeprobe tasks validate <file>...       validate task definition files
  codeprobe models list [--root <dir>]     list registered models
  codeprobe results list <model>           list runs for a model
  codeprobe results latest <model>         print the newest run directory
  codeprobe results validate <path>...     validate run directories
  codeprobe results compare <path>...      compare run directories
  codeprobe version                        print build identity
  codeprobe --role <enhancer|examiner>     legacy role entrypoint

Run 'codeprobe run -h' for the evaluation flags.`)
}
