package execution

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/eggoor/codeprobe/internal/task"
)

// SourceFile is one extracted submission file.
type SourceFile struct {
	Path     string `json:"path"`
	Bytes    int    `json:"bytes"`
	Language string `json:"language,omitempty"`
}

// ExtractionError describes why a model response could not be accepted.
type ExtractionError struct {
	Message string
}

func (e *ExtractionError) Error() string { return e.Message }

var packageReferencePattern = regexp.MustCompile(`(?i)<PackageReference\b`)
var projectReferencePattern = regexp.MustCompile(`(?i)<ProjectReference\b`)

// ExtractFiles parses fenced code blocks whose info string names a relative
// file path, for example:
//
//	```csharp file=Program.cs
//	...
//	```
//
// It validates paths, enforces the source policy, and rejects duplicate or
// binary content. It does not write anything to disk.
func ExtractFiles(response string, policy task.SourcePolicy) ([]SourceFile, error) {
	blocks, err := parseCodeBlocks(response)
	if err != nil {
		return nil, err
	}
	if len(blocks) == 0 {
		return nil, &ExtractionError{Message: "response contains no fenced code blocks with a file= attribute"}
	}

	maxFiles := policy.EffectiveMaxFiles()
	maxBytes := policy.EffectiveMaxBytes()
	if len(blocks) > maxFiles {
		return nil, &ExtractionError{Message: fmt.Sprintf(
			"response contains %d files, exceeding the source policy limit of %d", len(blocks), maxFiles)}
	}

	seenCaseInsensitive := make(map[string]string)
	var total int64
	files := make([]SourceFile, 0, len(blocks))

	for _, block := range blocks {
		cleaned := strings.TrimSpace(block.Path)
		if err := task.ValidateRelativePath(cleaned); err != nil {
			return nil, &ExtractionError{Message: fmt.Sprintf("invalid submitted path %q: %v", block.Path, err)}
		}
		key := strings.ToLower(cleaned)
		if previous, exists := seenCaseInsensitive[key]; exists {
			return nil, &ExtractionError{Message: fmt.Sprintf(
				"duplicate submitted path %q (also written as %q)", cleaned, previous)}
		}
		seenCaseInsensitive[key] = cleaned

		content := []byte(block.Content)
		if !utf8.Valid(content) {
			return nil, &ExtractionError{Message: fmt.Sprintf("file %q is not valid UTF-8", cleaned)}
		}
		if bytes.IndexByte(content, 0) >= 0 {
			return nil, &ExtractionError{Message: fmt.Sprintf("file %q contains a NUL byte", cleaned)}
		}
		total += int64(len(content))
		if total > maxBytes {
			return nil, &ExtractionError{Message: fmt.Sprintf(
				"submitted files total %d bytes, exceeding the source policy limit of %d", total, maxBytes)}
		}

		for _, pattern := range policy.ForbiddenPatterns {
			expression, err := regexp.Compile(pattern)
			if err != nil {
				return nil, fmt.Errorf("invalid source policy pattern %q: %w", pattern, err)
			}
			if expression.Match(content) {
				return nil, &ExtractionError{Message: fmt.Sprintf(
					"file %q matches forbidden pattern %q", cleaned, pattern)}
			}
		}
		if policy.ForbidPackageReferences {
			if packageReferencePattern.Match(content) {
				return nil, &ExtractionError{Message: fmt.Sprintf(
					"file %q references a third-party NuGet package, which the task forbids", cleaned)}
			}
			if projectReferencePattern.Match(content) {
				return nil, &ExtractionError{Message: fmt.Sprintf(
					"file %q references another project, which the task forbids", cleaned)}
			}
		}

		files = append(files, SourceFile{
			Path:     cleaned,
			Bytes:    len(content),
			Language: block.Language,
		})
	}

	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, nil
}

// WriteFiles writes extracted files below destination using create-exclusive
// semantics. The destination must already exist.
func WriteFiles(destination string, response string, policy task.SourcePolicy) ([]SourceFile, error) {
	files, err := ExtractFiles(response, policy)
	if err != nil {
		return nil, err
	}
	blocks, err := parseCodeBlocks(response)
	if err != nil {
		return nil, err
	}
	contents := make(map[string]string, len(blocks))
	for _, block := range blocks {
		contents[strings.TrimSpace(block.Path)] = block.Content
	}

	absoluteDestination, err := filepath.Abs(destination)
	if err != nil {
		return nil, fmt.Errorf("resolve destination: %w", err)
	}
	if err := os.MkdirAll(absoluteDestination, 0o755); err != nil {
		return nil, fmt.Errorf("create destination: %w", err)
	}

	for _, file := range files {
		target := filepath.Join(absoluteDestination, filepath.FromSlash(file.Path))
		relative, err := filepath.Rel(absoluteDestination, target)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return nil, &ExtractionError{Message: fmt.Sprintf("path %q escapes the destination", file.Path)}
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return nil, fmt.Errorf("create directory for %s: %w", file.Path, err)
		}
		handle, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			if errors.Is(err, os.ErrExist) {
				return nil, &ExtractionError{Message: fmt.Sprintf("file %q already exists", file.Path)}
			}
			return nil, fmt.Errorf("create %s: %w", file.Path, err)
		}
		if _, err := handle.WriteString(contents[file.Path]); err != nil {
			_ = handle.Close()
			return nil, fmt.Errorf("write %s: %w", file.Path, err)
		}
		if err := handle.Close(); err != nil {
			return nil, fmt.Errorf("close %s: %w", file.Path, err)
		}
	}
	return files, nil
}

type codeBlock struct {
	Path     string
	Language string
	Content  string
}

func parseCodeBlocks(response string) ([]codeBlock, error) {
	normalized := strings.ReplaceAll(response, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	lines := strings.Split(normalized, "\n")

	var blocks []codeBlock
	for index := 0; index < len(lines); index++ {
		trimmed := strings.TrimSpace(lines[index])
		if !strings.HasPrefix(trimmed, "```") && !strings.HasPrefix(trimmed, "~~~") {
			continue
		}
		fence := trimmed[:3]
		info := strings.TrimSpace(strings.TrimPrefix(trimmed, fence))
		if info != "" && !strings.Contains(info, "=") && looksLikeFilePath(info) {
			info = "file=" + info
		}
		language, path, hasPath := parseFenceInfo(info)
		if !hasPath {
			// Consume the block so its content is never interpreted as new
			// fences or silently accepted without a path.
			index = skipFence(lines, index, fence)
			continue
		}
		var buffer strings.Builder
		closed := false
		for index++; index < len(lines); index++ {
			if strings.HasPrefix(strings.TrimSpace(lines[index]), fence) &&
				strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[index]), fence)) == "" {
				closed = true
				break
			}
			buffer.WriteString(lines[index])
			buffer.WriteByte('\n')
		}
		if !closed {
			return nil, &ExtractionError{Message: fmt.Sprintf("unterminated code fence for %q", path)}
		}
		content := buffer.String()
		// Remove the single newline that belongs to the closing fence, not the
		// file content.
		content = strings.TrimSuffix(content, "\n")
		blocks = append(blocks, codeBlock{Path: path, Language: language, Content: content})
	}
	return blocks, nil
}

func skipFence(lines []string, start int, fence string) int {
	for index := start + 1; index < len(lines); index++ {
		if strings.HasPrefix(strings.TrimSpace(lines[index]), fence) {
			return index
		}
	}
	return len(lines)
}

func looksLikeFilePath(value string) bool {
	if strings.ContainsAny(value, " \t") {
		return false
	}
	if strings.Contains(value, "/") || strings.Contains(value, ".") {
		return true
	}
	return false
}

func parseFenceInfo(info string) (language, path string, ok bool) {
	fields := strings.Fields(info)
	if len(fields) == 0 {
		return "", "", false
	}
	if !strings.Contains(fields[0], "=") {
		language = fields[0]
		fields = fields[1:]
	}
	for _, field := range fields {
		key, value, found := strings.Cut(field, "=")
		if !found {
			continue
		}
		value = strings.Trim(value, `"'`)
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "file", "path", "filename":
			if value == "" {
				return "", "", false
			}
			return language, value, true
		}
	}
	if language != "" && looksLikeFilePath(language) {
		return "", language, true
	}
	return language, "", false
}
