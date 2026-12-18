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
	"github.com/eggoor/codeprobe/internal/stack"
	"github.com/eggoor/codeprobe/internal/stack/csharp"
)

func newPreflightRunner(t *testing.T, backend execution.Backend, resolved stack.Resolved, adapter stack.ExecutableAdapter) *runner {
	t.Helper()
	runDir, err := results.Create(t.TempDir(), "test-model", time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("results.Create() error = %v", err)
	}
	return &runner{
		opts: Options{
			Limits: execution.Limits{
				CPUCores:       2,
				MemoryBytes:    1 << 30,
				PIDs:           64,
				MaxOutputBytes: 1 << 20,
			},
		},
		runDir:   runDir,
		backend:  backend,
		resolved: resolved,
		adapter:  adapter,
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

func resolveCSharp(t *testing.T, selector string) (stack.Resolved, stack.ExecutableAdapter) {
	t.Helper()
	registry := stack.NewRegistry()
	adapter := csharp.New()
	if err := registry.Register(adapter); err != nil {
		t.Fatal(err)
	}
	resolver, err := stack.NewResolver(registry, nil)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := resolver.Resolve(context.Background(), stack.ResolveOptions{Selector: selector})
	if err != nil {
		t.Fatal(err)
	}
	return resolved, adapter
}

func TestVerifyToolchainSuccess(t *testing.T) {
	resolved, adapter := resolveCSharp(t, "csharp-dotnet@net10.0")
	backend := &scriptedBackend{
		results: map[string]execution.Result{
			"build": {ExitCode: 0, Stdout: "Build succeeded.\n"},
			"run":   {ExitCode: 0, Stdout: "codeprobe-toolchain-ok\n10.0.0\n"},
		},
	}
	r := newPreflightRunner(t, backend, resolved, adapter)
	version, err := r.verifyToolchain(context.Background())
	if err != nil {
		t.Fatalf("verifyToolchain() error = %v", err)
	}
	if version != "10.0.0" {
		t.Fatalf("version = %q, want 10.0.0", version)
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
	resolved, adapter := resolveCSharp(t, "csharp-dotnet@net8.0")
	backend := &scriptedBackend{
		results: map[string]execution.Result{
			"build": {ExitCode: 1, Stdout: "error NETSDK1045", Stderr: "build boom"},
			"run":   {ExitCode: 0, Stdout: "codeprobe-toolchain-ok\n8.0.0\n"},
		},
	}
	r := newPreflightRunner(t, backend, resolved, adapter)
	_, err := r.verifyToolchain(context.Background())
	if err == nil {
		t.Fatal("verifyToolchain() error = nil, want build failure")
	}
	if len(backend.calls) != 1 || backend.calls[0].Name != "build" {
		t.Fatalf("backend calls = %+v, want only build", backend.calls)
	}
	for _, want := range []string{"C# on .NET", "net8.0", "build", "build boom", "--stack"} {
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
	resolved, adapter := resolveCSharp(t, "csharp-dotnet@net10.0")
	backend := &scriptedBackend{
		results: map[string]execution.Result{
			"build": {ExitCode: 0},
			"run":   {ExitCode: 2, Stderr: "run boom"},
		},
	}
	r := newPreflightRunner(t, backend, resolved, adapter)
	_, err := r.verifyToolchain(context.Background())
	if err == nil {
		t.Fatal("verifyToolchain() error = nil, want run failure")
	}
	for _, want := range []string{"C# on .NET", "net10.0", "run", "run boom", "--stack"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error missing %q: %v", want, err)
		}
	}
	if log := readPreflightLog(t, r); !strings.Contains(log, "run boom") {
		t.Errorf("preflight log missing run output:\n%s", log)
	}
}

func TestVerifyToolchainWrongOutput(t *testing.T) {
	resolved, adapter := resolveCSharp(t, "csharp-dotnet@net10.0")
	backend := &scriptedBackend{
		results: map[string]execution.Result{
			"build": {ExitCode: 0},
			"run":   {ExitCode: 0, Stdout: strings.Repeat("é", 400) + "\xffwrong\n"},
		},
	}
	r := newPreflightRunner(t, backend, resolved, adapter)
	_, err := r.verifyToolchain(context.Background())
	if err == nil {
		t.Fatal("verifyToolchain() error = nil, want output mismatch")
	}
	for _, want := range []string{"C# on .NET", "net10.0", "output", "wrong", "--stack"} {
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
	resolved, adapter := resolveCSharp(t, "csharp-dotnet@net10.0")
	backend := &scriptedBackend{
		results: map[string]execution.Result{
			"build": {ExitCode: -1, TimedOut: true, Stderr: "build timed out output"},
			"run":   {ExitCode: 0, Stdout: "codeprobe-toolchain-ok\n10.0.0\n"},
		},
	}
	r := newPreflightRunner(t, backend, resolved, adapter)
	_, err := r.verifyToolchain(context.Background())
	if err == nil {
		t.Fatal("verifyToolchain() error = nil, want timeout")
	}
	if len(backend.calls) != 1 {
		t.Fatalf("backend calls = %d, want only build", len(backend.calls))
	}
	for _, want := range []string{"C# on .NET", "net10.0", "build", "timed out", "build timed out output"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error missing %q: %v", want, err)
		}
	}
	if !strings.Contains(readPreflightLog(t, r), "build timed out output") {
		t.Error("preflight log missing build output")
	}
}

func TestVerifyToolchainCancelledContext(t *testing.T) {
	resolved, adapter := resolveCSharp(t, "csharp-dotnet@net10.0")
	backend := &scriptedBackend{
		results: map[string]execution.Result{
			"build": {ExitCode: 0},
			"run":   {ExitCode: 0, Stdout: "codeprobe-toolchain-ok\n10.0.0\n"},
		},
	}
	r := newPreflightRunner(t, backend, resolved, adapter)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := r.verifyToolchain(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("verifyToolchain() error = %v, want context.Canceled", err)
	}
	if len(backend.calls) != 0 {
		t.Errorf("backend calls = %+v, want none", backend.calls)
	}
}
