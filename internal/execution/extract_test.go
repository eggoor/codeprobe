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
	_, err := ExtractFiles(response, task.SourcePolicy{ForbiddenPatterns: []string{`(?i)<PackageReference\b`}})
	if err == nil {
		t.Fatal("expected a package reference policy error")
	}
	if !IsPolicyViolation(err) {
		t.Fatalf("IsPolicyViolation(%v) = false, want true", err)
	}
	if !strings.Contains(err.Error(), "forbidden pattern") {
		t.Errorf("error = %v, want forbidden pattern mention", err)
	}
}

func TestExtractFilesEnforcesByteLimit(t *testing.T) {
	response := "```text file=a.txt\n12345\n```\n"
	if _, err := ExtractFiles(response, task.SourcePolicy{MaxBytes: 4}); err == nil {
		t.Fatal("expected a size policy error")
	}
}

func TestExtractFilesSupportsLongerFenceContainingBackticks(t *testing.T) {
	response := "````csharp file=Program.cs\n" +
		"// ```\n" +
		"Console.WriteLine(1);\n" +
		"````\n"
	destination := t.TempDir()
	if _, err := WriteFiles(destination, response, task.SourcePolicy{}); err != nil {
		t.Fatalf("WriteFiles() error = %v", err)
	}
	data, err := os.ReadFile(filepath.Join(destination, "Program.cs"))
	if err != nil {
		t.Fatalf("read written file: %v", err)
	}
	want := "// ```\nConsole.WriteLine(1);"
	if string(data) != want {
		t.Errorf("content = %q, want %q", data, want)
	}
}

func TestExtractFilesSkipsPathlessFenceWithInnerPathBlock(t *testing.T) {
	response := "````markdown\n" +
		"```csharp file=Fake.cs\n" +
		"bad\n" +
		"```\n" +
		"````\n\n" +
		"```csharp file=Real.cs\n" +
		"ok\n" +
		"```\n"
	files, err := ExtractFiles(response, task.SourcePolicy{})
	if err != nil {
		t.Fatalf("ExtractFiles() error = %v", err)
	}
	if len(files) != 1 || files[0].Path != "Real.cs" {
		t.Fatalf("files = %+v, want only Real.cs", files)
	}
}

func TestExtractFilesAcceptsTildeFence(t *testing.T) {
	response := "~~~csharp file=Program.cs\nConsole.WriteLine(1);\n~~~\n"
	files, err := ExtractFiles(response, task.SourcePolicy{})
	if err != nil {
		t.Fatalf("ExtractFiles() error = %v", err)
	}
	if len(files) != 1 || files[0].Path != "Program.cs" {
		t.Fatalf("unexpected files: %+v", files)
	}
}

func TestExtractFilesRejectsShorterClosingFence(t *testing.T) {
	response := "````csharp file=Program.cs\nConsole.WriteLine(1);\n```\n"
	_, err := ExtractFiles(response, task.SourcePolicy{})
	if err == nil || !strings.Contains(err.Error(), "unterminated") {
		t.Fatalf("ExtractFiles() error = %v, want unterminated fence error", err)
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

func TestExtractFilesClassifiesPolicyViolations(t *testing.T) {
	policyCases := []struct {
		name     string
		response string
		policy   task.SourcePolicy
	}{
		{
			name:     "too many files",
			response: "```csharp file=A.cs\na\n```\n```csharp file=B.cs\nb\n```\n",
			policy:   task.SourcePolicy{MaxFiles: 1},
		},
		{
			name:     "too many bytes",
			response: "```csharp file=A.cs\n12345\n```\n",
			policy:   task.SourcePolicy{MaxBytes: 4},
		},
		{
			name:     "forbidden pattern",
			response: "```csharp file=A.cs\nSystem.Diagnostics.Process\n```\n",
			policy:   task.SourcePolicy{ForbiddenPatterns: []string{"Process"}},
		},
		{
			name:     "package reference",
			response: "```xml file=App.csproj\n<PackageReference Include=\"x\" />\n```\n",
			policy:   task.SourcePolicy{ForbiddenPatterns: []string{`(?i)<PackageReference\b`}},
		},
		{
			name:     "path traversal",
			response: "```csharp file=../evil.cs\nbad\n```\n",
		},
	}
	for _, test := range policyCases {
		t.Run(test.name, func(t *testing.T) {
			_, err := ExtractFiles(test.response, test.policy)
			if err == nil {
				t.Fatal("expected an extraction error")
			}
			if !IsPolicyViolation(err) {
				t.Errorf("IsPolicyViolation(%v) = false, want true", err)
			}
		})
	}

	_, err := ExtractFiles("no code here", task.SourcePolicy{})
	if err == nil {
		t.Fatal("expected an extraction error")
	}
	if IsPolicyViolation(err) {
		t.Errorf("IsPolicyViolation(%v) = true, want false for missing code blocks", err)
	}
}
