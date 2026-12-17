package task

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ParseFile reads and parses a Markdown task definition.
func ParseFile(path string) (Task, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Task{}, fmt.Errorf("read task: %w", err)
	}
	task, err := ParseMarkdown(data, path)
	if err != nil {
		return Task{}, fmt.Errorf("parse %s: %w", filepath.Base(path), err)
	}
	return task, nil
}

// ParseMarkdown parses a task definition. The format is a small YAML-like
// front matter block followed by Markdown sections:
//
//	## Prompt
//	## Requirements
//	## Acceptance Criteria
//	## Execution
//
// The Execution section contains one fenced JSON block. See docs/task-format.md.
func ParseMarkdown(data []byte, sourcePath string) (Task, error) {
	text := normalizeText(string(data))

	front, body, err := splitFrontMatter(text)
	if err != nil {
		return Task{}, err
	}

	fields, err := parseFrontMatter(front)
	if err != nil {
		return Task{}, err
	}

	meta, err := parseFrontMatterFields(fields)
	if err != nil {
		return Task{}, err
	}

	sections, err := splitSections(body)
	if err != nil {
		return Task{}, err
	}

	prompt := strings.TrimSpace(sections["prompt"])
	if prompt == "" {
		return Task{}, errors.New("section '## Prompt' is required and must not be empty")
	}
	requirements, err := parseListSection(sections["requirements"], "Requirements")
	if err != nil {
		return Task{}, err
	}
	criteria, err := parseListSection(sections["acceptance criteria"], "Acceptance Criteria")
	if err != nil {
		return Task{}, err
	}

	execution := sections["execution"]
	if strings.TrimSpace(execution) == "" {
		return Task{}, errors.New("section '## Execution' is required")
	}
	spec, err := parseExecutionSpec(execution)
	if err != nil {
		return Task{}, fmt.Errorf("parse execution spec: %w", err)
	}

	description := strings.TrimSpace(meta.description)
	if description == "" {
		description = firstParagraph(prompt)
	}

	stackID := meta.stackID
	if strings.TrimSpace(stackID) == "" {
		stackID = StackAuto
	}
	var stackRequirements *StackRequirements
	if meta.stackLanguage != "" || meta.stackFramework != "" || meta.stackRuntime != "" {
		stackRequirements = &StackRequirements{
			Language:  meta.stackLanguage,
			Framework: meta.stackFramework,
			Runtime:   meta.stackRuntime,
		}
	}

	result := Task{
		ID:                 meta.id,
		Title:              meta.title,
		Difficulty:         Difficulty(meta.difficulty),
		Language:           meta.language,
		StackID:            stackID,
		StackRequirements:  stackRequirements,
		Description:        description,
		Requirements:       requirements,
		AcceptanceCriteria: criteria,
		Prompt:             prompt,
		BuildCommand:       strings.TrimSpace(spec.Build.Command),
		TimeoutSeconds:     meta.timeoutSeconds,
		Runs:               spec.Runs,
		SourcePolicy:       spec.SourcePolicy,
		EvaluationProfile:  "default",
		SourcePath:         sourcePath,
	}

	if err := ValidateExecutable(result); err != nil {
		return Task{}, err
	}
	return result, nil
}

// LoadCatalog loads every task definition in dir, validates it, and returns a
// catalog ordered by task ID. Task IDs must match their filenames, and
// difficulty must not decrease as task IDs increase.
func LoadCatalog(dir string) (*Catalog, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read tasks directory: %w", err)
	}

	catalog := NewCatalog()
	var previous Task

	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			continue
		}
		if !strings.EqualFold(filepath.Ext(name), ".md") {
			continue
		}
		if strings.EqualFold(name, "README.md") {
			continue
		}

		path := filepath.Join(dir, name)
		task, err := ParseFile(path)
		if err != nil {
			return nil, err
		}

		stem := strings.TrimSuffix(name, filepath.Ext(name))
		if task.ID != stem {
			return nil, fmt.Errorf(
				"task %s: ID %q must match filename stem %q",
				name, task.ID, stem,
			)
		}

		if previous.ID != "" && task.Difficulty.Rank() < previous.Difficulty.Rank() {
			return nil, fmt.Errorf(
				"task order violation: %s (%s) is easier than preceding %s (%s); tasks must be ordered from simple to complex",
				task.ID, task.Difficulty, previous.ID, previous.Difficulty,
			)
		}

		if err := catalog.Register(task); err != nil {
			return nil, fmt.Errorf("task %s: %w", name, err)
		}
		previous = task
	}

	if len(catalog.tasks) == 0 {
		return nil, fmt.Errorf("no task definitions found in %s", dir)
	}
	return catalog, nil
}

type frontMatterFields map[string]string

type frontMatterMeta struct {
	id             string
	title          string
	difficulty     string
	language       string
	stackID        string
	stackLanguage  string
	stackFramework string
	stackRuntime   string
	description    string
	timeoutSeconds int
}

func splitFrontMatter(text string) (string, string, error) {
	lines := strings.Split(text, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return "", "", errors.New("task file must start with a '---' front matter block")
	}

	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			return strings.Join(lines[1:i], "\n"), strings.Join(lines[i+1:], "\n"), nil
		}
	}
	return "", "", errors.New("unterminated front matter block")
}

func parseFrontMatter(text string) (frontMatterFields, error) {
	fields := make(frontMatterFields)
	for lineNumber, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			return nil, fmt.Errorf("front matter line %d: expected 'key: value'", lineNumber+1)
		}
		key = strings.TrimSpace(key)
		if key == "" {
			return nil, fmt.Errorf("front matter line %d: empty key", lineNumber+1)
		}
		if _, exists := fields[key]; exists {
			return nil, fmt.Errorf("front matter: duplicate key %q", key)
		}
		fields[key] = unquote(strings.TrimSpace(value))
	}
	return fields, nil
}

func parseFrontMatterFields(fields frontMatterFields) (frontMatterMeta, error) {
	var meta frontMatterMeta
	allowed := map[string]bool{
		"id":              true,
		"title":           true,
		"difficulty":      true,
		"language":        true,
		"stack_id":        true,
		"stack_language":  true,
		"stack_framework": true,
		"stack_runtime":   true,
		"description":     true,
		"timeout_seconds": true,
	}
	for key := range fields {
		if !allowed[key] {
			return meta, fmt.Errorf("front matter: unknown key %q", key)
		}
	}

	meta.id = fields["id"]
	meta.title = fields["title"]
	meta.difficulty = fields["difficulty"]
	meta.language = fields["language"]
	meta.stackID = fields["stack_id"]
	meta.stackLanguage = fields["stack_language"]
	meta.stackFramework = fields["stack_framework"]
	meta.stackRuntime = fields["stack_runtime"]
	meta.description = fields["description"]

	timeout := fields["timeout_seconds"]
	if timeout == "" {
		return meta, errors.New("front matter: timeout_seconds is required")
	}
	value, err := strconv.Atoi(timeout)
	if err != nil || value <= 0 {
		return meta, fmt.Errorf("front matter: timeout_seconds must be a positive integer, got %q", timeout)
	}
	meta.timeoutSeconds = value
	return meta, nil
}

func splitSections(body string) (map[string]string, error) {
	sections := make(map[string]string)
	var current string
	var buffer strings.Builder

	flush := func() {
		if current == "" {
			return
		}
		sections[current] = buffer.String()
		buffer.Reset()
	}

	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "## ") {
			flush()
			name := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(line, "## ")))
			if name == "" {
				return nil, errors.New("empty level-2 section heading")
			}
			if _, exists := sections[name]; exists {
				return nil, fmt.Errorf("duplicate section '## %s'", name)
			}
			current = name
			continue
		}
		if current != "" {
			buffer.WriteString(line)
			buffer.WriteByte('\n')
		}
	}
	flush()
	return sections, nil
}

func parseListSection(text, name string) ([]string, error) {
	if strings.TrimSpace(text) == "" {
		return nil, fmt.Errorf("section '## %s' is required", name)
	}

	var items []string
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		item, ok := trimListItem(line)
		if ok {
			items = append(items, item)
			continue
		}
		if strings.HasPrefix(raw, " ") || strings.HasPrefix(raw, "\t") {
			if len(items) == 0 {
				return nil, fmt.Errorf("section '## %s' has an indented continuation without a list item", name)
			}
			items[len(items)-1] += " " + line
			continue
		}
		return nil, fmt.Errorf("section '## %s' must contain a Markdown list, got %q", name, line)
	}

	if len(items) == 0 {
		return nil, fmt.Errorf("section '## %s' must contain at least one list item", name)
	}
	for _, item := range items {
		if strings.TrimSpace(item) == "" {
			return nil, fmt.Errorf("section '## %s' contains an empty list item", name)
		}
	}
	return items, nil
}

func trimListItem(line string) (string, bool) {
	if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ") || strings.HasPrefix(line, "+ ") {
		return strings.TrimSpace(line[2:]), true
	}
	dot := strings.Index(line, ". ")
	if dot > 0 {
		prefix := line[:dot]
		if _, err := strconv.Atoi(prefix); err == nil {
			return strings.TrimSpace(line[dot+2:]), true
		}
	}
	return "", false
}

type executionBuild struct {
	Command string `json:"command"`
}

type executionSpec struct {
	Build        executionBuild `json:"build"`
	Runs         []RunSpec      `json:"runs"`
	SourcePolicy SourcePolicy   `json:"source_policy,omitempty"`
}

func parseExecutionSpec(section string) (executionSpec, error) {
	block, err := extractJSONFence(section)
	if err != nil {
		return executionSpec{}, err
	}
	decoder := json.NewDecoder(bytes.NewReader([]byte(block)))
	decoder.DisallowUnknownFields()

	var spec executionSpec
	if err := decoder.Decode(&spec); err != nil {
		return executionSpec{}, fmt.Errorf("decode JSON: %w", err)
	}
	if err := expectJSONEOF(decoder); err != nil {
		return executionSpec{}, fmt.Errorf("execution JSON: %w", err)
	}
	if strings.TrimSpace(spec.Build.Command) == "" {
		return executionSpec{}, errors.New("build.command is required")
	}
	if len(spec.Runs) == 0 {
		return executionSpec{}, errors.New("at least one run is required")
	}
	return spec, nil
}

func extractJSONFence(section string) (string, error) {
	lines := strings.Split(section, "\n")
	var blocks []string
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(line, "```") {
			continue
		}
		info := strings.TrimSpace(strings.TrimPrefix(line, "```"))
		if info != "" && !strings.EqualFold(info, "json") {
			continue
		}
		var buffer strings.Builder
		found := false
		for j := i + 1; j < len(lines); j++ {
			if strings.TrimSpace(lines[j]) == "```" {
				blocks = append(blocks, buffer.String())
				i = j
				found = true
				break
			}
			buffer.WriteString(lines[j])
			buffer.WriteByte('\n')
		}
		if !found {
			return "", errors.New("unterminated fenced JSON block")
		}
	}
	if len(blocks) == 0 {
		return "", errors.New("execution section must contain a fenced JSON block")
	}
	if len(blocks) > 1 {
		return "", errors.New("execution section must contain exactly one fenced JSON block")
	}
	return blocks[0], nil
}

func expectJSONEOF(decoder *json.Decoder) error {
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return errors.New("contains trailing data")
		}
		return fmt.Errorf("contains trailing data: %w", err)
	}
	return nil
}

func firstParagraph(text string) string {
	for _, paragraph := range strings.Split(text, "\n\n") {
		trimmed := strings.TrimSpace(paragraph)
		if trimmed == "" {
			continue
		}
		return strings.Join(strings.Fields(trimmed), " ")
	}
	return ""
}

func normalizeText(text string) string {
	text = strings.TrimPrefix(text, "\ufeff")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return text
}

func unquote(value string) string {
	if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
		if decoded, err := strconv.Unquote(value); err == nil {
			return decoded
		}
	}
	if len(value) >= 2 && value[0] == '\'' && value[len(value)-1] == '\'' {
		return value[1 : len(value)-1]
	}
	return value
}
