package task

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestTaskEffectiveStackID(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{"unset defaults to auto", "", StackAuto},
		{"blank defaults to auto", "   ", StackAuto},
		{"explicit auto", StackAuto, StackAuto},
		{"explicit canonical", "csharp-dotnet", "csharp-dotnet"},
		{"trimmed canonical", " csharp-dotnet ", "csharp-dotnet"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			spec := Task{StackID: test.value}
			if got := spec.EffectiveStackID(); got != test.want {
				t.Errorf("EffectiveStackID() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestTaskStackJSONRoundTripAndBackwardCompatibility(t *testing.T) {
	spec := validTaskForValidation()
	spec.StackID = "csharp-dotnet"
	spec.StackRequirements = &StackRequirements{
		Language:  "csharp",
		Framework: ".NET",
		Runtime:   "dotnet",
	}

	data, err := json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	var decoded Task
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.StackID != spec.StackID {
		t.Errorf("stack ID = %q, want %q", decoded.StackID, spec.StackID)
	}
	if decoded.StackRequirements == nil || *decoded.StackRequirements != *spec.StackRequirements {
		t.Errorf("stack requirements = %+v, want %+v", decoded.StackRequirements, spec.StackRequirements)
	}

	legacyJSON := `{
		"id": "task-001",
		"title": "Hello World",
		"difficulty": "easy",
		"language": "csharp",
		"description": "Print Hello World",
		"requirements": ["Print the exact greeting"],
		"acceptance_criteria": ["Output matches expected text"],
		"timeout_seconds": 30
	}`
	var legacy Task
	if err := json.Unmarshal([]byte(legacyJSON), &legacy); err != nil {
		t.Fatal(err)
	}
	if legacy.StackID != "" || legacy.StackRequirements != nil {
		t.Errorf("legacy task unexpectedly gained stack fields: %+v", legacy)
	}
	if got := legacy.EffectiveStackID(); got != StackAuto {
		t.Errorf("legacy EffectiveStackID() = %q, want %q", got, StackAuto)
	}
	if err := Validate(legacy); err != nil {
		t.Fatalf("legacy task failed validation: %v", err)
	}

	legacyData, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(legacyData), "stack_id") || strings.Contains(string(legacyData), "stack_requirements") {
		t.Errorf("legacy task JSON gained stack fields: %s", legacyData)
	}
}

func TestValidateStackSelectionAndRequirements(t *testing.T) {
	validIDs := []string{"", "   ", StackAuto, "csharp-dotnet", "go", "python_3.12", "node-20"}
	for _, id := range validIDs {
		spec := validTaskForValidation()
		spec.StackID = id
		if err := Validate(spec); err != nil {
			t.Errorf("StackID %q rejected: %v", id, err)
		}
	}

	validRequirements := []*StackRequirements{
		nil,
		{Language: "csharp"},
		{Language: "csharp", Framework: ".NET", Runtime: "dotnet"},
	}
	for _, requirements := range validRequirements {
		spec := validTaskForValidation()
		spec.StackRequirements = requirements
		if err := Validate(spec); err != nil {
			t.Errorf("StackRequirements %+v rejected: %v", requirements, err)
		}
	}

	invalidIDs := []struct {
		value string
		want  string
	}{
		{"CSharp", "stack_id"},
		{"csharp dotnet", "stack_id"},
		{"-csharp", "stack_id"},
		{"csharp@preview", "stack_id"},
		{" csharp-dotnet ", "whitespace"},
	}
	for _, test := range invalidIDs {
		spec := validTaskForValidation()
		spec.StackID = test.value
		err := Validate(spec)
		if err == nil {
			t.Errorf("StackID %q unexpectedly accepted", test.value)
			continue
		}
		if !strings.Contains(err.Error(), test.want) {
			t.Errorf("StackID %q error %q does not contain %q", test.value, err, test.want)
		}
	}

	invalidRequirements := []struct {
		name         string
		requirements *StackRequirements
		want         string
	}{
		{"empty object", &StackRequirements{}, "at least one"},
		{"blank language", &StackRequirements{Language: " "}, "language"},
		{"padded framework", &StackRequirements{Framework: " .NET"}, "framework"},
		{"blank runtime", &StackRequirements{Runtime: "\t"}, "runtime"},
	}
	for _, test := range invalidRequirements {
		t.Run(test.name, func(t *testing.T) {
			spec := validTaskForValidation()
			spec.StackRequirements = test.requirements
			err := Validate(spec)
			if err == nil {
				t.Fatal("expected validation error")
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Errorf("error %q does not contain %q", err, test.want)
			}
		})
	}
}

func TestParseMarkdownLegacyTaskDefaultsToAutoStack(t *testing.T) {
	spec, err := ParseMarkdown([]byte(markdownTaskWithStackFrontMatter("")), "task-001-demo.md")
	if err != nil {
		t.Fatal(err)
	}
	if spec.StackID != StackAuto {
		t.Errorf("StackID = %q, want %q", spec.StackID, StackAuto)
	}
	if spec.EffectiveStackID() != StackAuto {
		t.Errorf("EffectiveStackID() = %q, want %q", spec.EffectiveStackID(), StackAuto)
	}
	if spec.StackRequirements != nil {
		t.Errorf("StackRequirements = %+v, want nil", spec.StackRequirements)
	}
	if spec.BuildCommand == "" || len(spec.Runs) != 1 || len(spec.AcceptanceCriteria) == 0 {
		t.Errorf("legacy execution fields were not preserved: %+v", spec)
	}
}

func TestParseMarkdownStackSelectionAndRequirements(t *testing.T) {
	extra := "stack_id: csharp-dotnet\n" +
		"stack_language: csharp\n" +
		"stack_framework: .NET\n" +
		"stack_runtime: dotnet\n"
	spec, err := ParseMarkdown([]byte(markdownTaskWithStackFrontMatter(extra)), "task-001-demo.md")
	if err != nil {
		t.Fatal(err)
	}
	if spec.StackID != "csharp-dotnet" {
		t.Errorf("StackID = %q, want csharp-dotnet", spec.StackID)
	}
	want := StackRequirements{Language: "csharp", Framework: ".NET", Runtime: "dotnet"}
	if spec.StackRequirements == nil || *spec.StackRequirements != want {
		t.Errorf("StackRequirements = %+v, want %+v", spec.StackRequirements, want)
	}

	auto, err := ParseMarkdown([]byte(markdownTaskWithStackFrontMatter("stack_id: auto\n")), "task-001-demo.md")
	if err != nil {
		t.Fatal(err)
	}
	if auto.StackID != StackAuto {
		t.Errorf("explicit auto StackID = %q, want %q", auto.StackID, StackAuto)
	}
}

func TestStackRequirementsDoNotSelectStack(t *testing.T) {
	spec, err := ParseMarkdown(
		[]byte(markdownTaskWithStackFrontMatter("stack_language: csharp\n")),
		"task-001-demo.md",
	)
	if err != nil {
		t.Fatal(err)
	}
	if spec.StackID != StackAuto || spec.EffectiveStackID() != StackAuto {
		t.Errorf("requirements changed stack selection: StackID = %q", spec.StackID)
	}
	if spec.StackRequirements == nil || spec.StackRequirements.Language != "csharp" {
		t.Errorf("StackRequirements = %+v, want language csharp", spec.StackRequirements)
	}
}

func TestParseMarkdownRejectsInvalidStackDefinition(t *testing.T) {
	tests := []struct {
		name  string
		extra string
		want  string
	}{
		{"non-canonical stack ID", "stack_id: CSharp\n", "stack_id"},
		{"stack selector instead of ID", "stack_id: csharp@preview\n", "stack_id"},
		{"blank stack requirement", "stack_language: \" \"\n", "stack requirement language"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := ParseMarkdown(
				[]byte(markdownTaskWithStackFrontMatter(test.extra)),
				"task-001-demo.md",
			)
			if err == nil {
				t.Fatal("expected parse error")
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Errorf("error %q does not contain %q", err, test.want)
			}
		})
	}
}

func TestBundledCatalogTasksDefaultToAutoStack(t *testing.T) {
	catalog, err := LoadCatalog("../../tasks")
	if err != nil {
		t.Fatal(err)
	}
	tasks := catalog.List()
	if len(tasks) == 0 {
		t.Fatal("bundled catalog is empty")
	}
	for _, spec := range tasks {
		if spec.StackID != StackAuto {
			t.Errorf("task %s StackID = %q, want %q", spec.ID, spec.StackID, StackAuto)
		}
		if spec.StackRequirements != nil {
			t.Errorf("task %s unexpectedly has stack requirements: %+v", spec.ID, spec.StackRequirements)
		}
	}
}

func markdownTaskWithStackFrontMatter(extraFrontMatter string) string {
	return `---
id: task-001-demo
title: Demo task
difficulty: trivial
language: csharp
` + extraFrontMatter + `timeout_seconds: 30
---
## Prompt

Write a program that exits with code 0.

## Requirements

- Build the project.

## Acceptance Criteria

- The build succeeds.

## Execution

` + "```json" + `
{
  "build": {"command": "dotnet build App.csproj -c Release"},
  "runs": [
    {
      "name": "run",
      "command": "dotnet run --project App.csproj --no-build",
      "checks": [
        {"name": "exit", "type": "exit_code", "exit_code": 0}
      ]
    }
  ]
}
` + "```" + `
`
}
