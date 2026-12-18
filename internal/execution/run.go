package execution

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"
)

type limitedWriter struct {
	buffer    bytes.Buffer
	limit     int64
	written   int64
	truncated bool
}

func (w *limitedWriter) Write(data []byte) (int, error) {
	original := len(data)
	w.written += int64(original)
	remaining := w.limit - int64(w.buffer.Len())
	if remaining <= 0 {
		w.truncated = true
		return original, nil
	}
	if int64(len(data)) > remaining {
		data = data[:remaining]
		w.truncated = true
	}
	_, _ = w.buffer.Write(data)
	// Report the full write even when the tail was discarded, so callers such
	// as os/exec do not treat truncation as a short write.
	return original, nil
}

func (w *limitedWriter) String() string {
	if w.truncated {
		return w.buffer.String() + "\n[output truncated]\n"
	}
	return w.buffer.String()
}

// dotnetIsolationEnv disables .NET build servers and shared compilation so
// that no process of one submission may outlive its build or influence another
// one, and the build does not wait for a server that the sandbox blocks.
var dotnetIsolationEnv = []string{
	"DOTNET_CLI_USE_MSBUILD_SERVER=0",
	"MSBUILDDISABLENODEREUSE=1",
	"UseSharedCompilation=false",
}

func sanitizedEnvironment(extra []string) []string {
	base := []string{
		"PATH=" + os.Getenv("PATH"),
		"LANG=C",
		"LC_ALL=C",
		"TZ=UTC",
		"TERM=dumb",
		"NO_COLOR=1",
		"DOTNET_NOLOGO=1",
		"DOTNET_CLI_TELEMETRY_OPTOUT=1",
		"DOTNET_SKIP_FIRST_TIME_EXPERIENCE=1",
	}
	base = append(base, dotnetIsolationEnv...)
	base = append(base, extra...)
	return base
}

func resolvedLimits(specLimits, backendLimits Limits) Limits {
	result := backendLimits
	if specLimits.Timeout > 0 {
		result.Timeout = specLimits.Timeout
	}
	if specLimits.MaxOutputBytes > 0 {
		result.MaxOutputBytes = specLimits.MaxOutputBytes
	}
	if specLimits.PIDs > 0 {
		result.PIDs = specLimits.PIDs
	}
	if specLimits.MemoryBytes > 0 {
		result.MemoryBytes = specLimits.MemoryBytes
	}
	if specLimits.CPUCores > 0 {
		result.CPUCores = specLimits.CPUCores
	}
	return result
}

// runCommand executes one process with a timeout, bounded output, and a
// minimal environment. It never returns a nil Result.
func runCommand(
	parent context.Context,
	backendName string,
	executable string,
	args []string,
	spec CommandSpec,
	limits Limits,
) Result {
	result := Result{
		Name:     spec.Name,
		Command:  spec.Command,
		Backend:  backendName,
		ExitCode: -1,
	}
	effective := resolvedLimits(spec.Limits, limits)
	timeout := effective.Timeout
	if timeout <= 0 {
		timeout = DefaultLimits().Timeout
	}
	maxOutput := effective.MaxOutputBytes
	if maxOutput <= 0 {
		maxOutput = DefaultLimits().MaxOutputBytes
	}

	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()

	command := exec.CommandContext(ctx, executable, args...)
	command.Env = sanitizedEnvironment(spec.Env)
	if spec.Dir != "" {
		command.Dir = spec.Dir
	}
	if spec.Stdin != "" {
		command.Stdin = strings.NewReader(spec.Stdin)
	}

	stdout := &limitedWriter{limit: maxOutput}
	stderr := &limitedWriter{limit: maxOutput}
	command.Stdout = stdout
	command.Stderr = stderr
	configureProcess(command)

	start := time.Now()
	if err := command.Start(); err != nil {
		result.Duration = time.Since(start)
		result.DurationMS = float64(result.Duration) / float64(time.Millisecond)
		result.Error = err.Error()
		return result
	}

	wait := make(chan error, 1)
	go func() {
		wait <- command.Wait()
	}()

	var waitErr error
	timedOut := false
	select {
	case waitErr = <-wait:
	case <-ctx.Done():
		timedOut = errors.Is(ctx.Err(), context.DeadlineExceeded)
		killProcessTree(command)
		select {
		case waitErr = <-wait:
		case <-time.After(10 * time.Second):
			waitErr = errors.New("process did not exit after kill")
		}
	}

	result.Duration = time.Since(start)
	result.DurationMS = float64(result.Duration) / float64(time.Millisecond)
	result.Stdout = stdout.String()
	result.Stderr = stderr.String()
	result.StdoutBytes = int(stdout.written)
	result.StderrBytes = int(stderr.written)
	result.StdoutTruncated = stdout.truncated
	result.StderrTruncated = stderr.truncated
	result.TimedOut = timedOut

	if command.ProcessState != nil {
		result.ExitCode = command.ProcessState.ExitCode()
		result.PeakMemoryBytes = processPeakMemory(command.ProcessState)
	}
	if waitErr != nil && !timedOut {
		result.Error = waitErr.Error()
	}
	if timedOut {
		result.Error = "command exceeded the " + timeout.String() + " timeout"
	}
	return result
}
