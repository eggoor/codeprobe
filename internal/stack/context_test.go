package stack

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func TestOpenProjectTraversesDeterministically(t *testing.T) {
	projectDir := t.TempDir()
	writeProjectFile(t, projectDir, "z.csproj", "<Project />")
	writeProjectFile(t, projectDir, "app.csproj", "<Project />")
	writeProjectFile(t, projectDir, "src/main.cs", "Console.WriteLine();")
	writeProjectFile(t, projectDir, "src/nested/a.txt", "nested")
	writeProjectFile(t, projectDir, ".git/config", "ignored")
	writeProjectFile(t, projectDir, ".codeprobe/state", "ignored")

	project, err := OpenProject(projectDir)
	if err != nil {
		t.Fatal(err)
	}
	if project.Truncated() {
		t.Fatal("small project should not be truncated")
	}
	gotPaths := make([]string, 0, len(project.Files()))
	for _, file := range project.Files() {
		gotPaths = append(gotPaths, file.Path)
	}
	wantPaths := []string{"app.csproj", "src/main.cs", "src/nested/a.txt", "z.csproj"}
	if !reflect.DeepEqual(gotPaths, wantPaths) {
		t.Fatalf("Files paths = %v, want %v", gotPaths, wantPaths)
	}
	if !sort.StringsAreSorted(gotPaths) {
		t.Fatalf("Files paths are not sorted: %v", gotPaths)
	}

	data, err := project.ReadFile("src/main.cs")
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "Console.WriteLine();" {
		t.Fatalf("ReadFile content = %q", data)
	}
	if !project.HasFile("app.csproj") {
		t.Fatal("expected app.csproj in snapshot")
	}
	if project.HasFile(".git/config") {
		t.Fatal(".git must not be inspected")
	}
	if project.HasFile("../outside.txt") {
		t.Fatal("traversal path must not be reported")
	}
	if _, err := project.ReadFile("missing.txt"); !errors.Is(err, ErrFileNotFound) {
		t.Fatalf("missing file error = %v, want ErrFileNotFound", err)
	}
	if _, err := project.ReadFile("../outside.txt"); err == nil {
		t.Fatal("traversal read must fail")
	}
	if _, err := project.ReadFile("/etc/hosts"); err == nil {
		t.Fatal("absolute read must fail")
	}

	// Mutating the returned slice must not mutate the context.
	files := project.Files()
	files[0].Path = "mutated"
	if project.Files()[0].Path == "mutated" {
		t.Fatal("Files returned mutable context storage")
	}

	// Reopening produces identical deterministic output.
	again, err := OpenProject(projectDir)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(project.Files(), again.Files()) {
		t.Fatalf("repeated open differs: %v vs %v", project.Files(), again.Files())
	}
	if project.Root() == "" || !filepath.IsAbs(project.Root()) {
		t.Fatalf("Root() = %q, want absolute path", project.Root())
	}

	// Files created after the snapshot are not visible in the existing context.
	writeProjectFile(t, projectDir, "late.cs", "late")
	if project.HasFile("late.cs") {
		t.Fatal("snapshot must not include files created after open")
	}
	if _, err := project.ReadFile("late.cs"); !errors.Is(err, ErrFileNotFound) {
		t.Fatalf("late file error = %v, want ErrFileNotFound", err)
	}
}

func TestOpenProjectSymlinkBoundaries(t *testing.T) {
	base := t.TempDir()
	projectDir := filepath.Join(base, "project")
	outsideDir := filepath.Join(base, "outside")
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outsideDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeProjectFile(t, projectDir, "inside.txt", "inside")
	writeProjectFile(t, outsideDir, "secret.txt", "secret")

	if err := os.Symlink(filepath.Join(outsideDir, "secret.txt"), filepath.Join(projectDir, "link.txt")); err != nil {
		t.Skipf("symlink not supported in test environment: %v", err)
	}
	if err := os.Symlink(outsideDir, filepath.Join(projectDir, "linkdir")); err != nil {
		t.Skipf("symlink not supported in test environment: %v", err)
	}

	project, err := OpenProject(projectDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range project.Files() {
		if file.Path == "link.txt" || strings.HasPrefix(file.Path, "linkdir/") {
			t.Fatalf("symlink escaped into snapshot: %q", file.Path)
		}
	}
	if project.HasFile("link.txt") || project.HasFile("linkdir/secret.txt") {
		t.Fatal("symlinked outside files must not be visible")
	}
	if _, err := project.ReadFile("link.txt"); !errors.Is(err, ErrFileNotFound) {
		t.Fatalf("link read error = %v, want ErrFileNotFound", err)
	}
	if _, err := project.ReadFile("linkdir/secret.txt"); !errors.Is(err, ErrFileNotFound) {
		t.Fatalf("linkdir read error = %v, want ErrFileNotFound", err)
	}
	data, err := project.ReadFile("inside.txt")
	if err != nil || string(data) != "inside" {
		t.Fatalf("inside read = (%q, %v)", data, err)
	}
}

func TestOpenProjectBounds(t *testing.T) {
	t.Run("max files", func(t *testing.T) {
		projectDir := t.TempDir()
		writeProjectFile(t, projectDir, "a.txt", "a")
		writeProjectFile(t, projectDir, "b.txt", "b")
		writeProjectFile(t, projectDir, "c.txt", "c")

		options := DefaultProjectOptions()
		options.MaxFiles = 2
		first, err := OpenProjectWithOptions(projectDir, options)
		if err != nil {
			t.Fatal(err)
		}
		if !first.Truncated() {
			t.Fatal("expected truncated context")
		}
		if len(first.Files()) != 2 {
			t.Fatalf("got %d files, want 2", len(first.Files()))
		}
		second, err := OpenProjectWithOptions(projectDir, options)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(first.Files(), second.Files()) {
			t.Fatalf("bounded traversal is not deterministic: %v vs %v", first.Files(), second.Files())
		}
	})

	t.Run("max depth", func(t *testing.T) {
		projectDir := t.TempDir()
		writeProjectFile(t, projectDir, "root.txt", "root")
		writeProjectFile(t, projectDir, "sub/a.txt", "a")
		writeProjectFile(t, projectDir, "sub/deep/b.txt", "b")

		options := DefaultProjectOptions()
		options.MaxDepth = 1
		project, err := OpenProjectWithOptions(projectDir, options)
		if err != nil {
			t.Fatal(err)
		}
		if !project.Truncated() {
			t.Fatal("expected depth truncation")
		}
		if !project.HasFile("root.txt") || !project.HasFile("sub/a.txt") {
			t.Fatalf("expected shallow files, got %v", project.Files())
		}
		if project.HasFile("sub/deep/b.txt") {
			t.Fatal("file below max depth must not be inspected")
		}
	})

	t.Run("max file bytes", func(t *testing.T) {
		projectDir := t.TempDir()
		writeProjectFile(t, projectDir, "big.txt", strings.Repeat("x", 2048))
		writeProjectFile(t, projectDir, "ok.txt", strings.Repeat("y", 1024))

		options := DefaultProjectOptions()
		options.MaxFileBytes = 1024
		project, err := OpenProjectWithOptions(projectDir, options)
		if err != nil {
			t.Fatal(err)
		}
		if !project.HasFile("big.txt") {
			t.Fatal("large file metadata should remain visible")
		}
		if _, err := project.ReadFile("big.txt"); !errors.Is(err, ErrFileTooLarge) {
			t.Fatalf("big file error = %v, want ErrFileTooLarge", err)
		}
		data, err := project.ReadFile("ok.txt")
		if err != nil || len(data) != 1024 {
			t.Fatalf("ok file read = (%d bytes, %v)", len(data), err)
		}
	})

	t.Run("invalid inputs", func(t *testing.T) {
		if _, err := OpenProject(""); err == nil {
			t.Fatal("empty directory must be rejected")
		}
		if _, err := OpenProject(filepath.Join(t.TempDir(), "missing")); err == nil {
			t.Fatal("missing directory must be rejected")
		}
		options := DefaultProjectOptions()
		options.MaxFiles = -1
		if _, err := OpenProjectWithOptions(t.TempDir(), options); err == nil {
			t.Fatal("negative bound must be rejected")
		}
	})
}

func TestOpenProjectRejectsCodeProbeRepository(t *testing.T) {
	repoRoot := codeProbeRepoRoot(t)
	project, err := OpenProject(repoRoot)
	if project != nil {
		t.Fatal("CodeProbe repository must not produce a project context")
	}
	if !errors.Is(err, ErrCodeProbeRepository) {
		t.Fatalf("error = %v, want ErrCodeProbeRepository", err)
	}

	// A different project's go.mod is not excluded.
	projectDir := t.TempDir()
	writeProjectFile(t, projectDir, "go.mod", "module example.com/target\n\ngo 1.27\n")
	if _, err := OpenProject(projectDir); err != nil {
		t.Fatalf("ordinary project rejected: %v", err)
	}
}
