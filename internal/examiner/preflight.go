package examiner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/eggoor/codeprobe/internal/execution"
	"github.com/eggoor/codeprobe/internal/measurement"
)

// The C# toolchain probe is kept together here so it can move to a language
// adapter later.
const (
	toolchainProjectName     = "App.csproj"
	toolchainProgramName     = "Program.cs"
	toolchainProbeLine       = "codeprobe-toolchain-ok"
	toolchainBuildCommand    = "dotnet build App.csproj -c Release --nologo"
	toolchainRunCommand      = "dotnet run --project App.csproj -c Release --no-build"
	toolchainBuildTimeout    = 3 * time.Minute
	toolchainRunTimeout      = time.Minute
	toolchainLogPath         = "raw/commands/toolchain-preflight.log"
	toolchainOutputTailBytes = 600
)

const toolchainProgramSource = `System.Console.WriteLine("` + toolchainProbeLine + `");` + "\n"

func toolchainProjectFile(targetFramework string) string {
	return `<Project Sdk="Microsoft.NET.Sdk">
  <PropertyGroup>
    <OutputType>Exe</OutputType>
    <TargetFramework>` + targetFramework + `</TargetFramework>
  </PropertyGroup>
</Project>
`
}

func toolchainBuildSpec(workDir string, limits execution.Limits) execution.CommandSpec {
	limits.Timeout = toolchainBuildTimeout
	return execution.CommandSpec{
		Name:    "build",
		Command: toolchainBuildCommand,
		Dir:     workDir,
		Limits:  limits,
	}
}

func toolchainRunSpec(workDir string, limits execution.Limits) execution.CommandSpec {
	limits.Timeout = toolchainRunTimeout
	return execution.CommandSpec{
		Name:    "run",
		Command: toolchainRunCommand,
		Dir:     workDir,
		Limits:  limits,
	}
}

// verifyToolchain builds and runs a minimal known-good project through the
// configured backend before any prompt is sent to the model under test.
func (r *runner) verifyToolchain(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	execRoot, err := os.MkdirTemp("", "codeprobe-preflight-")
	if err != nil {
		return fmt.Errorf("create toolchain preflight directory: %w", err)
	}
	defer os.RemoveAll(execRoot)
	workDir := filepath.Join(execRoot, "work")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return fmt.Errorf("create toolchain preflight workspace: %w", err)
	}
	project := toolchainProjectFile(r.opts.TargetFramework)
	if err := os.WriteFile(filepath.Join(workDir, toolchainProjectName), []byte(project), 0o644); err != nil {
		return fmt.Errorf("write toolchain preflight project: %w", err)
	}
	if err := os.WriteFile(filepath.Join(workDir, toolchainProgramName), []byte(toolchainProgramSource), 0o644); err != nil {
		return fmt.Errorf("write toolchain preflight program: %w", err)
	}

	buildResult, buildErr := r.backend.Execute(ctx, toolchainBuildSpec(workDir, r.opts.Limits))
	if buildErr != nil {
		buildResult.Command = toolchainBuildCommand
		buildResult.ExitCode = -1
		buildResult.Error = buildErr.Error()
		if err := r.saveToolchainLog(buildResult, nil); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		return r.toolchainFailure("build", "could not start: "+buildErr.Error(), buildErr.Error())
	}

	var runResult *execution.Result
	if buildResult.ExitCode == 0 && !buildResult.TimedOut {
		if err := ctx.Err(); err != nil {
			_ = r.saveToolchainLog(buildResult, nil)
			return err
		}
		result, runErr := r.backend.Execute(ctx, toolchainRunSpec(workDir, r.opts.Limits))
		if runErr != nil {
			result.Command = toolchainRunCommand
			result.ExitCode = -1
			result.Error = runErr.Error()
			if err := r.saveToolchainLog(buildResult, &result); err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			return r.toolchainFailure("run", "could not start: "+runErr.Error(), runErr.Error())
		}
		runResult = &result
	}

	if err := r.saveToolchainLog(buildResult, runResult); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	if buildResult.ExitCode != 0 || buildResult.TimedOut {
		detail := fmt.Sprintf("exited with code %d", buildResult.ExitCode)
		if buildResult.TimedOut {
			detail = "timed out"
		}
		return r.toolchainFailure("build", detail, toolchainResultOutput(buildResult))
	}
	if runResult.ExitCode != 0 || runResult.TimedOut {
		detail := fmt.Sprintf("exited with code %d", runResult.ExitCode)
		if runResult.TimedOut {
			detail = "timed out"
		}
		return r.toolchainFailure("run", detail, toolchainResultOutput(*runResult))
	}
	actual := measurement.NormalizeOutput(runResult.Stdout)
	if actual != toolchainProbeLine {
		detail := fmt.Sprintf("printed %q, want %q", toolchainOutputTail(actual, 120), toolchainProbeLine)
		return r.toolchainFailure("output", detail, toolchainResultOutput(*runResult))
	}
	return nil
}

func toolchainResultOutput(result execution.Result) string {
	return result.Stdout + "\n" + result.Stderr
}

func (r *runner) saveToolchainLog(build execution.Result, run *execution.Result) error {
	var builder strings.Builder
	builder.WriteString(buildLogText(build))
	if run != nil {
		builder.WriteString("\n")
		builder.WriteString(buildLogText(*run))
	} else {
		builder.WriteString("\n# run skipped: build did not succeed\n")
	}
	return r.runDir.WriteText(toolchainLogPath, builder.String())
}

func (r *runner) toolchainFailure(stage, detail, output string) error {
	message := fmt.Sprintf(
		"target framework %s cannot be built and run with backend %s: %s failed (%s)",
		r.opts.TargetFramework, r.backend.Name(), stage, detail,
	)
	if tail := toolchainOutputTail(output, toolchainOutputTailBytes); tail != "" {
		message += "\noutput tail:\n" + tail
	}
	message += "\ninstall the .NET SDK that provides " + r.opts.TargetFramework +
		" (or use a Docker image that includes it), or pass --target-framework to select an installed framework"
	return errors.New(message)
}

func toolchainOutputTail(output string, limit int) string {
	if limit <= 0 || output == "" {
		return ""
	}
	if len(output) > limit {
		output = output[len(output)-limit:]
	}
	return strings.ToValidUTF8(output, "")
}
