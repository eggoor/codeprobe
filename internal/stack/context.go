package stack

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

var (
	// ErrCodeProbeRepository is returned when the explicitly supplied project
	// directory is CodeProbe's own source repository. CodeProbe never inspects
	// its own repository as implicit target-project context.
	ErrCodeProbeRepository = errors.New("refusing to inspect CodeProbe's own repository as implicit project context")
	// ErrFileNotFound is returned when a requested file is not in the bounded
	// project snapshot.
	ErrFileNotFound = errors.New("project file not found")
	// ErrFileTooLarge is returned when a file exceeds the configured read limit.
	ErrFileTooLarge = errors.New("project file exceeds read limit")
)

const codeProbeModulePath = "github.com/eggoor/codeprobe"

// ProjectOptions bounds project inspection and file reads.
type ProjectOptions struct {
	// MaxFiles is the maximum number of regular files captured in the snapshot.
	MaxFiles int
	// MaxDepth is the maximum subdirectory depth inspected below the root.
	// Zero selects the default; root-level files are always at depth zero.
	MaxDepth int
	// MaxFileBytes is the maximum file size that ReadFile will read.
	MaxFileBytes int64
}

// DefaultProjectOptions returns conservative inspection bounds.
func DefaultProjectOptions() ProjectOptions {
	return ProjectOptions{
		MaxFiles:     2048,
		MaxDepth:     16,
		MaxFileBytes: 1 << 20,
	}
}

// ProjectFile is one bounded, relative project-file record.
type ProjectFile struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// ProjectContext is a read-only snapshot of an explicitly supplied project
// directory. Inspection is bounded and deterministic; symlinks are never
// followed, and reads are restricted to regular files captured in the snapshot.
type ProjectContext struct {
	root      string
	options   ProjectOptions
	files     []ProjectFile
	byPath    map[string]ProjectFile
	truncated bool
	stopped   bool
}

// OpenProject inspects an explicitly supplied project directory using default
// bounds. It never substitutes the current working directory.
func OpenProject(dir string) (*ProjectContext, error) {
	return OpenProjectWithOptions(dir, DefaultProjectOptions())
}

// OpenProjectWithOptions inspects an explicitly supplied project directory
// with bounded traversal. It rejects CodeProbe's own repository root.
func OpenProjectWithOptions(dir string, options ProjectOptions) (*ProjectContext, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, errors.New("project directory is required")
	}
	normalized, err := normalizeProjectOptions(options)
	if err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve project directory: %w", err)
	}
	abs = filepath.Clean(abs)

	root, err := os.OpenRoot(abs)
	if err != nil {
		return nil, fmt.Errorf("open project directory %q: %w", abs, err)
	}
	defer root.Close()

	self, err := isCodeProbeRepositoryRoot(root)
	if err != nil {
		return nil, fmt.Errorf("inspect project directory %q: %w", abs, err)
	}
	if self {
		return nil, fmt.Errorf("%w: %s", ErrCodeProbeRepository, abs)
	}

	project := &ProjectContext{
		root:    abs,
		options: normalized,
		byPath:  make(map[string]ProjectFile),
	}
	if err := project.walk(root, ".", 0); err != nil {
		return nil, err
	}
	sort.Slice(project.files, func(i, j int) bool {
		return project.files[i].Path < project.files[j].Path
	})
	return project, nil
}

// Root returns the absolute root path of the project context.
func (p *ProjectContext) Root() string {
	if p == nil {
		return ""
	}
	return p.root
}

// Truncated reports whether traversal stopped because a bound was reached.
func (p *ProjectContext) Truncated() bool {
	return p != nil && p.truncated
}

// Files returns a sorted copy of the captured project-file records.
func (p *ProjectContext) Files() []ProjectFile {
	if p == nil {
		return nil
	}
	return append([]ProjectFile(nil), p.files...)
}

// HasFile reports whether a relative path exists in the project snapshot.
func (p *ProjectContext) HasFile(rel string) bool {
	if p == nil {
		return false
	}
	clean, err := cleanProjectPath(rel)
	if err != nil {
		return false
	}
	_, ok := p.byPath[clean]
	return ok
}

// ReadFile reads a regular file captured in the project snapshot. Paths that
// were not present at open time, traversal paths, and symlinks are rejected.
func (p *ProjectContext) ReadFile(rel string) ([]byte, error) {
	if p == nil {
		return nil, errors.New("project context is nil")
	}
	clean, err := cleanProjectPath(rel)
	if err != nil {
		return nil, err
	}
	file, ok := p.byPath[clean]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrFileNotFound, rel)
	}
	if file.Size > p.options.MaxFileBytes {
		return nil, fmt.Errorf("%w: %s (%d bytes)", ErrFileTooLarge, clean, file.Size)
	}

	root, err := os.OpenRoot(p.root)
	if err != nil {
		return nil, fmt.Errorf("open project directory %q: %w", p.root, err)
	}
	defer root.Close()

	local := filepath.FromSlash(clean)
	info, err := root.Lstat(local)
	if err != nil {
		return nil, fmt.Errorf("read project file %q: %w", clean, err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("project file %q is no longer a regular file", clean)
	}
	if info.Size() > p.options.MaxFileBytes {
		return nil, fmt.Errorf("%w: %s (%d bytes)", ErrFileTooLarge, clean, info.Size())
	}
	fileHandle, err := root.Open(local)
	if err != nil {
		return nil, fmt.Errorf("read project file %q: %w", clean, err)
	}
	defer fileHandle.Close()
	data, err := io.ReadAll(io.LimitReader(fileHandle, p.options.MaxFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read project file %q: %w", clean, err)
	}
	if int64(len(data)) > p.options.MaxFileBytes {
		return nil, fmt.Errorf("%w: %s", ErrFileTooLarge, clean)
	}
	return data, nil
}

func normalizeProjectOptions(options ProjectOptions) (ProjectOptions, error) {
	if options.MaxFiles < 0 || options.MaxDepth < 0 || options.MaxFileBytes < 0 {
		return ProjectOptions{}, errors.New("project inspection limits must not be negative")
	}
	defaults := DefaultProjectOptions()
	if options.MaxFiles == 0 {
		options.MaxFiles = defaults.MaxFiles
	}
	if options.MaxDepth == 0 {
		options.MaxDepth = defaults.MaxDepth
	}
	if options.MaxFileBytes == 0 {
		options.MaxFileBytes = defaults.MaxFileBytes
	}
	return options, nil
}

func (p *ProjectContext) walk(root *os.Root, relDir string, depth int) error {
	if p.stopped {
		return nil
	}
	dir, err := root.Open(filepath.FromSlash(relDir))
	if err != nil {
		return fmt.Errorf("read project directory %q: %w", displayRelDir(relDir), err)
	}
	entries, readErr := dir.ReadDir(-1)
	closeErr := dir.Close()
	if readErr != nil {
		return fmt.Errorf("read project directory %q: %w", displayRelDir(relDir), readErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close project directory %q: %w", displayRelDir(relDir), closeErr)
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name() < entries[j].Name()
	})

	for _, entry := range entries {
		if p.stopped {
			return nil
		}
		name := entry.Name()
		if name == "" || name == "." || name == ".." {
			continue
		}
		rel := name
		if relDir != "." {
			rel = relDir + "/" + name
		}
		info, err := root.Lstat(filepath.FromSlash(rel))
		if err != nil {
			return fmt.Errorf("inspect project path %q: %w", rel, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			// Never follow symlinks, even when their target is inside root.
			continue
		}
		if info.IsDir() {
			if name == ".git" || name == ".codeprobe" {
				continue
			}
			if depth+1 > p.options.MaxDepth {
				p.truncated = true
				continue
			}
			if err := p.walk(root, rel, depth+1); err != nil {
				return err
			}
			continue
		}
		if !info.Mode().IsRegular() {
			continue
		}
		if len(p.files) >= p.options.MaxFiles {
			p.truncated = true
			p.stopped = true
			return nil
		}
		file := ProjectFile{Path: rel, Size: info.Size()}
		p.files = append(p.files, file)
		p.byPath[rel] = file
	}
	return nil
}

func displayRelDir(relDir string) string {
	if relDir == "." || relDir == "" {
		return "."
	}
	return relDir
}

func cleanProjectPath(name string) (string, error) {
	if name == "" || name == "." || strings.ContainsRune(name, '\x00') {
		return "", fmt.Errorf("invalid project path %q", name)
	}
	if strings.Contains(name, `\`) || strings.HasPrefix(name, "/") || path.IsAbs(name) || filepath.IsAbs(name) {
		return "", fmt.Errorf("project path %q must be relative", name)
	}
	cleaned := path.Clean(name)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", fmt.Errorf("project path %q escapes project context", name)
	}
	return cleaned, nil
}

func isCodeProbeRepositoryRoot(root *os.Root) (bool, error) {
	info, err := root.Lstat("go.mod")
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return false, nil
	}
	if info.Size() > 1<<20 {
		return false, nil
	}
	data, err := root.ReadFile("go.mod")
	if err != nil {
		return false, err
	}
	return goModulePath(data) == codeProbeModulePath, nil
}

func goModulePath(data []byte) string {
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "module" {
			return strings.Trim(fields[1], `"`)
		}
	}
	return ""
}
