//go:build darwin

package execution

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newTestSandbox(t *testing.T) Backend {
	t.Helper()
	backend, err := newSandboxBackend(Config{
		Workspace: t.TempDir(),
		Limits:    Limits{Timeout: 30 * time.Second, MemoryBytes: 1 << 30, PIDs: 64, CPUCores: 1},
	})
	if err != nil {
		t.Fatalf("newSandboxBackend() error = %v", err)
	}
	if err := backend.Check(context.Background()); err != nil {
		t.Skipf("sandbox-exec unavailable: %v", err)
	}
	return backend
}

func TestSandboxExecRunsCommand(t *testing.T) {
	backend := newTestSandbox(t)
	workspace := t.TempDir()
	result, err := backend.Execute(context.Background(), CommandSpec{
		Name:    "echo",
		Command: "echo sandbox-ok",
		Dir:     workspace,
	})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result.ExitCode != 0 {
		t.Fatalf("ExitCode = %d, stderr = %s", result.ExitCode, result.Stderr)
	}
	if strings.TrimSpace(result.Stdout) != "sandbox-ok" {
		t.Errorf("stdout = %q", result.Stdout)
	}
}

func TestSandboxExecDeniesWriteOutsideWorkspace(t *testing.T) {
	backend := newTestSandbox(t)
	workspace := t.TempDir()
	outside := filepath.Join(os.TempDir(), "codeprobe-sandbox-escape-"+randomID())
	t.Cleanup(func() { _ = os.Remove(outside) })

	result, err := backend.Execute(context.Background(), CommandSpec{
		Name:    "escape",
		Command: "echo escaped > " + shellQuote(outside),
		Dir:     workspace,
	})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result.ExitCode == 0 {
		t.Fatalf("write outside workspace unexpectedly succeeded")
	}
	if _, err := os.Stat(outside); err == nil {
		t.Fatal("file outside the workspace was created")
	}
}

func TestSandboxExecDeniesNetwork(t *testing.T) {
	backend := newTestSandbox(t)
	workspace := t.TempDir()
	result, err := backend.Execute(context.Background(), CommandSpec{
		Name:    "network",
		Command: "curl -sS --max-time 3 http://example.com >/dev/null",
		Dir:     workspace,
		Limits:  Limits{Timeout: 10 * time.Second},
	})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result.ExitCode == 0 {
		t.Fatal("network request unexpectedly succeeded inside the sandbox")
	}
}

func TestSandboxExecBuildsDotnetProject(t *testing.T) {
	if os.Getenv("CODEPROBE_SANDBOX_DOTNET_TEST") == "" {
		t.Skip("set CODEPROBE_SANDBOX_DOTNET_TEST=1 to run the .NET sandbox integration test")
	}
	backend := newTestSandbox(t)
	workspace := t.TempDir()
	writeTestProject(t, workspace)

	build, err := backend.Execute(context.Background(), CommandSpec{
		Name:    "build",
		Command: "dotnet build App.csproj -c Release --nologo",
		Dir:     workspace,
		Limits:  Limits{Timeout: 2 * time.Minute},
	})
	if err != nil {
		t.Fatalf("build error = %v", err)
	}
	if build.ExitCode != 0 {
		t.Fatalf("build exit = %d\nstdout:\n%s\nstderr:\n%s", build.ExitCode, build.Stdout, build.Stderr)
	}
	if combined := build.Stdout + build.Stderr; strings.Contains(combined, "MSBuild server") {
		t.Fatalf("build output should not mention MSBuild server:\n%s", combined)
	}

	run, err := backend.Execute(context.Background(), CommandSpec{
		Name:    "run",
		Command: "dotnet run --project App.csproj -c Release --no-build",
		Dir:     workspace,
		Limits:  Limits{Timeout: 30 * time.Second},
	})
	if err != nil {
		t.Fatalf("run error = %v", err)
	}
	if run.ExitCode != 0 {
		t.Fatalf("run exit = %d\nstdout:\n%s\nstderr:\n%s", run.ExitCode, run.Stdout, run.Stderr)
	}
	if strings.TrimSpace(run.Stdout) != "hello" {
		t.Errorf("stdout = %q, want hello", run.Stdout)
	}
}

func writeTestProject(t *testing.T, directory string) {
	t.Helper()
	project := `<Project Sdk="Microsoft.NET.Sdk">
  <PropertyGroup>
    <OutputType>Exe</OutputType>
    <TargetFramework>net10.0</TargetFramework>
    <ImplicitUsings>enable</ImplicitUsings>
  </PropertyGroup>
</Project>
`
	program := "Console.WriteLine(\"hello\");\n"
	if err := os.WriteFile(filepath.Join(directory, "App.csproj"), []byte(project), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "Program.cs"), []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}
