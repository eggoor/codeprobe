package examiner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/eggoor/codeprobe/internal/execution"
	"github.com/eggoor/codeprobe/internal/results"
)

func newPreflightRunner(t *testing.T, backend execution.Backend, framework string) *runner {
	t.Helper()
	runDir, err := results.Create(t.TempDir(), "test-model", time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("results.Create() error = %v", err)
	}
	return &runner{
		opts: Options{
			TargetFramework: framework,
			Limits: execution.Limits{
				CPUCores:       2,
				MemoryBytes:    1 << 30,
				PIDs:           64,
				MaxOutputBytes: 1 << 20,
			},
		},
		runDir:  runDir,
		backend: backend,
	}
}

func readPreflightLog(t *testing.T, r *runner) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(r.runDir.Path, filepath.FromSlash(toolchainLogPath)))
	if err != nil {
		t.Fatalf("read toolchain preflight log: %v", err)
	}
	return string(data)
}

func TestToolchainProgramDoesNotDependOnImplicitUsings(t *testing.T) {
	if !strings.Contains(toolchainProgramSource, "System.Console.WriteLine") {
		t.Errorf("toolchain program must use a fully qualified call, got %q", toolchainProgramSource)
	}
}

func TestVerifyToolchainSuccess(t *testing.T) {
	backend := &scriptedBackend{
		results: map[string]execution.Result{
			"build": {ExitCode: 0, Stdout: "Build succeeded.\n"},
			"run":   {ExitCode: 0, Stdout: "codeprobe-toolchain-ok\r\n"},
		},
	}
	r := newPreflightRunner(t, backend, "net10.0")
	if err := r.verifyToolchain(context.Background()); err != nil {
		t.Fatalf("verifyToolchain() error = %v", err)
	}
	if len(backend.calls) != 2 {
		t.Fatalf("backend calls = %d, want 2", len(backend.calls))
	}
	build, run := backend.calls[0], backend.calls[1]
	if build.Name != "build" || build.Command != "dotnet build App.csproj -c Release --nologo" {
		t.Errorf("build call = %+v", build)
	}
	if run.Name != "run" || run.Command != "dotnet run --project App.csproj -c Release --no-build" {
		t.Errorf("run call = %+v", run)
	}
	if build.Dir == "" || build.Dir != run.Dir || filepath.Base(build.Dir) != "work" {
		t.Errorf("build dir = %q, run dir = %q, want shared work directory", build.Dir, run.Dir)
	}
	if build.Limits.Timeout != 3*time.Minute {
		t.Errorf("build timeout = %s, want 3m", build.Limits.Timeout)
	}
	if run.Limits.Timeout != time.Minute {
		t.Errorf("run timeout = %s, want 1m", run.Limits.Timeout)
	}
	if build.Limits.CPUCores != 2 || build.Limits.MemoryBytes != 1<<30 ||
		build.Limits.PIDs != 64 || build.Limits.MaxOutputBytes != 1<<20 {
		t.Errorf("build limits = %+v, want copied from options", build.Limits)
	}
	log := readPreflightLog(t, r)
	for _, want := range []string{"Build succeeded.", "codeprobe-toolchain-ok"} {
		if !strings.Contains(log, want) {
			t.Errorf("preflight log missing %q:\n%s", want, log)
		}
	}
}

func TestVerifyToolchainBuildFailureSkipsRun(t *testing.T) {
	backend := &scriptedBackend{
		results: map[string]execution.Result{
			"build": {ExitCode: 1, Stdout: "error NETSDK1045", Stderr: "build boom"},
			"run":   {ExitCode: 0, Stdout: "codeprobe-toolchain-ok\n"},
		},
	}
	r := newPreflightRunner(t, backend, "net8.0")
	err := r.verifyToolchain(context.Background())
	if err == nil {
		t.Fatal("verifyToolchain() error = nil, want build failure")
	}
	if len(backend.calls) != 1 || backend.calls[0].Name != "build" {
		t.Fatalf("backend calls = %+v, want only build", backend.calls)
	}
	for _, want := range []string{"net8.0", "test", "build", "build boom", "--target-framework"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error missing %q: %v", want, err)
		}
	}
	log := readPreflightLog(t, r)
	if !strings.Contains(log, "build boom") || !strings.Contains(log, "error NETSDK1045") {
		t.Errorf("preflight log missing build output:\n%s", log)
	}
}

func TestVerifyToolchainRunFailure(t *testing.T) {
	backend := &scriptedBackend{
		results: map[string]execution.Result{
			"build": {ExitCode: 0},
			"run":   {ExitCode: 2, Stderr: "run boom"},
		},
	}
	r := newPreflightRunner(t, backend, "net10.0")
	err := r.verifyToolchain(context.Background())
	if err == nil {
		t.Fatal("verifyToolchain() error = nil, want run failure")
	}
	for _, want := range []string{"net10.0", "test", "run", "run boom", "--target-framework"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error missing %q: %v", want, err)
		}
	}
	if log := readPreflightLog(t, r); !strings.Contains(log, "run boom") {
		t.Errorf("preflight log missing run output:\n%s", log)
	}
}

func TestVerifyToolchainWrongOutput(t *testing.T) {
	backend := &scriptedBackend{
		results: map[string]execution.Result{
			"build": {ExitCode: 0},
			"run":   {ExitCode: 0, Stdout: strings.Repeat("é", 400) + "\xffwrong\n"},
		},
	}
	r := newPreflightRunner(t, backend, "net10.0")
	err := r.verifyToolchain(context.Background())
	if err == nil {
		t.Fatal("verifyToolchain() error = nil, want output mismatch")
	}
	for _, want := range []string{"net10.0", "test", "output", "wrong", "--target-framework"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error missing %q: %v", want, err)
		}
	}
	if !utf8.ValidString(err.Error()) {
		t.Error("error is not valid UTF-8")
	}
	if !strings.Contains(readPreflightLog(t, r), "wrong") {
		t.Error("preflight log missing run output")
	}
}

func TestVerifyToolchainTimeout(t *testing.T) {
	backend := &scriptedBackend{
		results: map[string]execution.Result{
			"build": {ExitCode: -1, TimedOut: true, Stderr: "build timed out output"},
			"run":   {ExitCode: 0, Stdout: "codeprobe-toolchain-ok\n"},
		},
	}
	r := newPreflightRunner(t, backend, "net10.0")
	err := r.verifyToolchain(context.Background())
	if err == nil {
		t.Fatal("verifyToolchain() error = nil, want timeout")
	}
	if len(backend.calls) != 1 {
		t.Fatalf("backend calls = %d, want only build", len(backend.calls))
	}
	for _, want := range []string{"net10.0", "test", "build", "timed out", "build timed out output"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error missing %q: %v", want, err)
		}
	}
	if !strings.Contains(readPreflightLog(t, r), "build timed out output") {
		t.Error("preflight log missing build output")
	}
}

func TestVerifyToolchainCancelledContext(t *testing.T) {
	backend := &scriptedBackend{
		results: map[string]execution.Result{
			"build": {ExitCode: 0},
			"run":   {ExitCode: 0, Stdout: "codeprobe-toolchain-ok\n"},
		},
	}
	r := newPreflightRunner(t, backend, "net10.0")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := r.verifyToolchain(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("verifyToolchain() error = %v, want context.Canceled", err)
	}
	if len(backend.calls) != 0 {
		t.Errorf("backend calls = %+v, want none", backend.calls)
	}
}
