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

const (
	toolchainBuildTimeout    = 3 * time.Minute
	toolchainRunTimeout      = time.Minute
	toolchainLogPath         = "raw/commands/toolchain-preflight.log"
	toolchainOutputTailBytes = 600
)

// verifyToolchain builds and runs a known-good canary through the configured
// backend before any prompt is sent to the model under test. It returns the
// reported toolchain/runtime version.
func (r *runner) verifyToolchain(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	canary, err := r.adapter.Canary(r.resolved)
	if err != nil {
		return "", fmt.Errorf("build canary for %s: %w", r.stackDisplayName(), err)
	}
	buildCommand, err := r.adapter.BuildCommand(r.resolved)
	if err != nil {
		return "", fmt.Errorf("resolve build command for %s: %w", r.stackDisplayName(), err)
	}
	runCommand, err := r.adapter.RunCommand(r.resolved, nil)
	if err != nil {
		return "", fmt.Errorf("resolve run command for %s: %w", r.stackDisplayName(), err)
	}

	execRoot, err := os.MkdirTemp("", "codeprobe-preflight-")
	if err != nil {
		return "", fmt.Errorf("create toolchain preflight directory: %w", err)
	}
	defer os.RemoveAll(execRoot)
	workDir := filepath.Join(execRoot, "work")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return "", fmt.Errorf("create toolchain preflight workspace: %w", err)
	}
	for name, content := range canary.Files {
		target := filepath.Join(workDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return "", fmt.Errorf("create toolchain preflight directory for %s: %w", name, err)
		}
		if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
			return "", fmt.Errorf("write toolchain preflight file %s: %w", name, err)
		}
	}

	buildSpec := execution.CommandSpec{
		Name:    "build",
		Command: buildCommand,
		Dir:     workDir,
		Limits:  withTimeout(r.opts.Limits, toolchainBuildTimeout),
	}
	runSpec := execution.CommandSpec{
		Name:    "run",
		Command: runCommand,
		Dir:     workDir,
		Limits:  withTimeout(r.opts.Limits, toolchainRunTimeout),
	}

	buildResult, buildErr := r.backend.Execute(ctx, buildSpec)
	if buildErr != nil {
		buildResult.Command = buildCommand
		buildResult.ExitCode = -1
		buildResult.Error = buildErr.Error()
		if err := r.saveToolchainLog(buildResult, nil); err != nil {
			return "", err
		}
		if err := ctx.Err(); err != nil {
			return "", err
		}
		return "", r.toolchainFailure("build", "could not start: "+buildErr.Error(), buildErr.Error())
	}

	var runResult *execution.Result
	if buildResult.ExitCode == 0 && !buildResult.TimedOut {
		if err := ctx.Err(); err != nil {
			_ = r.saveToolchainLog(buildResult, nil)
			return "", err
		}
		result, runErr := r.backend.Execute(ctx, runSpec)
		if runErr != nil {
			result.Command = runCommand
			result.ExitCode = -1
			result.Error = runErr.Error()
			if err := r.saveToolchainLog(buildResult, &result); err != nil {
				return "", err
			}
			if err := ctx.Err(); err != nil {
				return "", err
			}
			return "", r.toolchainFailure("run", "could not start: "+runErr.Error(), runErr.Error())
		}
		runResult = &result
	}

	if err := r.saveToolchainLog(buildResult, runResult); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}

	if buildResult.ExitCode != 0 || buildResult.TimedOut {
		detail := fmt.Sprintf("exited with code %d", buildResult.ExitCode)
		if buildResult.TimedOut {
			detail = "timed out"
		}
		return "", r.toolchainFailure("build", detail, toolchainResultOutput(buildResult))
	}
	if runResult.ExitCode != 0 || runResult.TimedOut {
		detail := fmt.Sprintf("exited with code %d", runResult.ExitCode)
		if runResult.TimedOut {
			detail = "timed out"
		}
		return "", r.toolchainFailure("run", detail, toolchainResultOutput(*runResult))
	}
	lines := strings.Split(measurement.NormalizeOutput(runResult.Stdout), "\n")
	marker := ""
	version := ""
	if len(lines) > 0 {
		marker = lines[0]
	}
	if len(lines) > 1 {
		version = strings.TrimSpace(lines[1])
	}
	if marker != canary.Marker {
		detail := fmt.Sprintf("printed %q, want %q", toolchainOutputTail(marker, 120), canary.Marker)
		return "", r.toolchainFailure("output", detail, toolchainResultOutput(*runResult))
	}
	if version == "" {
		return "", r.toolchainFailure("output", "did not report a toolchain version on stdout line 2", toolchainResultOutput(*runResult))
	}
	return version, nil
}

func withTimeout(limits execution.Limits, timeout time.Duration) execution.Limits {
	limits.Timeout = timeout
	return limits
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
		"%s cannot be built and run with backend %s: %s failed (%s)",
		r.stackDisplayName(), r.backend.Name(), stage, detail,
	)
	if tail := toolchainOutputTail(output, toolchainOutputTailBytes); tail != "" {
		message += "\noutput tail:\n" + tail
	}
	message += "\ninstall the toolchain required by " + r.stackDisplayName() + ", or pass --stack to select a stack that matches the available toolchain"
	return errors.New(message)
}

func (r *runner) stackDisplayName() string {
	name := strings.TrimSpace(r.resolved.Spec.DisplayName)
	if name == "" {
		name = string(r.resolved.Spec.ID)
	}
	version := ""
	if r.resolved.Spec.Framework != nil && strings.TrimSpace(r.resolved.Spec.Framework.Version) != "" {
		version = r.resolved.Spec.Framework.Version
	} else if r.resolved.Spec.Runtime != nil && strings.TrimSpace(r.resolved.Spec.Runtime.Version) != "" {
		version = r.resolved.Spec.Runtime.Version
	} else if strings.TrimSpace(r.resolved.Spec.Language.Version) != "" {
		version = r.resolved.Spec.Language.Version
	}
	if version == "" {
		return name
	}
	return name + " " + version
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
