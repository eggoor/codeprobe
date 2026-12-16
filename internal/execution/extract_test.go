package execution

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eggoor/codeprobe/internal/task"
)

func TestExtractFilesAcceptsPaths(t *testing.T) {
	response := "Here is the project.\n\n" +
		"```csharp file=Program.cs\nConsole.WriteLine(\"hi\");\n```\n\n" +
		"```xml file=App.csproj\n<Project Sdk=\"Microsoft.NET.Sdk\" />\n```\n"

	files, err := ExtractFiles(response, task.SourcePolicy{})
	if err != nil {
		t.Fatalf("ExtractFiles() error = %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("got %d files, want 2", len(files))
	}
	if files[0].Path != "App.csproj" || files[1].Path != "Program.cs" {
		t.Errorf("unexpected order: %+v", files)
	}
}

func TestExtractFilesAcceptsBarePathFence(t *testing.T) {
	response := "```Program.cs\nConsole.WriteLine(1);\n```\n"
	files, err := ExtractFiles(response, task.SourcePolicy{})
	if err != nil {
		t.Fatalf("ExtractFiles() error = %v", err)
	}
	if len(files) != 1 || files[0].Path != "Program.cs" {
		t.Fatalf("unexpected files: %+v", files)
	}
}

func TestExtractFilesRejectsMissingPath(t *testing.T) {
	response := "```csharp\nConsole.WriteLine(1);\n```\n"
	if _, err := ExtractFiles(response, task.SourcePolicy{}); err == nil {
		t.Fatal("expected an error for a code block without a file path")
	}
}

func TestExtractFilesRejectsTraversal(t *testing.T) {
	response := "```csharp file=../evil.cs\nbad\n```\n"
	if _, err := ExtractFiles(response, task.SourcePolicy{}); err == nil {
		t.Fatal("expected an error for path traversal")
	}
}

func TestExtractFilesRejectsDuplicatePath(t *testing.T) {
	response := "```csharp file=Program.cs\na\n```\n```csharp file=program.cs\nb\n```\n"
	if _, err := ExtractFiles(response, task.SourcePolicy{}); err == nil {
		t.Fatal("expected an error for duplicate paths")
	}
}

func TestExtractFilesRejectsPackageReference(t *testing.T) {
	response := "```xml file=App.csproj\n<PackageReference Include=\"x\" />\n```\n"
	_, err := ExtractFiles(response, task.SourcePolicy{ForbidPackageReferences: true})
	if err == nil {
		t.Fatal("expected a package reference policy error")
	}
	if !strings.Contains(err.Error(), "NuGet") {
		t.Errorf("error = %v, want NuGet mention", err)
	}
}

func TestExtractFilesEnforcesByteLimit(t *testing.T) {
	response := "```text file=a.txt\n12345\n```\n"
	if _, err := ExtractFiles(response, task.SourcePolicy{MaxBytes: 4}); err == nil {
		t.Fatal("expected a size policy error")
	}
}

func TestWriteFilesWritesOnlyInsideDestination(t *testing.T) {
	destination := t.TempDir()
	response := "```csharp file=src/Program.cs\nclass P {}\n```\n"
	files, err := WriteFiles(destination, response, task.SourcePolicy{})
	if err != nil {
		t.Fatalf("WriteFiles() error = %v", err)
	}
	if len(files) != 1 {
		t.Fatalf("got %d files, want 1", len(files))
	}
	data, err := os.ReadFile(filepath.Join(destination, "src", "Program.cs"))
	if err != nil {
		t.Fatalf("read written file: %v", err)
	}
	if string(data) != "class P {}" {
		t.Errorf("content = %q", data)
	}
}

func TestRunCommandTimeout(t *testing.T) {
	result := runCommand(
		context.Background(),
		"test",
		"/bin/sh",
		[]string{"-c", "sleep 5"},
		CommandSpec{Name: "timeout", Limits: Limits{Timeout: 100 * time.Millisecond}},
		DefaultLimits(),
	)
	if !result.TimedOut {
		t.Fatalf("TimedOut = false, want true (error: %s)", result.Error)
	}
	if result.Duration > 2*time.Second {
		t.Errorf("timeout took too long: %v", result.Duration)
	}
}

func TestRunCommandTruncatesOutput(t *testing.T) {
	result := runCommand(
		context.Background(),
		"test",
		"/bin/sh",
		[]string{"-c", "printf 'abcdefghij'"},
		CommandSpec{Name: "output", Limits: Limits{MaxOutputBytes: 5, Timeout: time.Second}},
		DefaultLimits(),
	)
	if !result.StdoutTruncated {
		t.Fatal("StdoutTruncated = false, want true")
	}
	if result.StdoutBytes != 10 {
		t.Errorf("StdoutBytes = %d, want 10", result.StdoutBytes)
	}
}
