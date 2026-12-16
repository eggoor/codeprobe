---
id: task-008-json-scoreboard
title: JSON scoreboard
difficulty: hard
language: csharp
timeout_seconds: 180
---
## Prompt

Create a .NET console application that reads a JSON array of scoreboard entries from standard input. Each entry has a string `name` and an integer `score`. Write a leaderboard to standard output.

For each entry, write one line in the form `name: score`. Sort by descending score, then by ascending name. If two entries have the same name, keep both entries as separate rows.

If the input is empty, print nothing and exit with code 0. If the input is malformed or an entry is missing a field or has the wrong type, exit with code 2 and print `invalid input` to standard error.

The project must contain `App.csproj` and `Program.cs`. Use the target framework supplied in the evaluation context. You may use `System.Text.Json` from the base class library but must not reference third-party packages.

## Requirements

- Read all standard input as UTF-8.
- Parse a JSON array of objects with `name` and `score` fields.
- Sort by score descending, then name ascending using ordinal comparison.
- Write `name: score` lines.
- Reject malformed input with exit code 2 and `invalid input` on standard error.
- Use only the .NET base class library.

## Acceptance Criteria

- The project builds in Release configuration.
- Entries are ordered by score, then name.
- Duplicate names remain separate rows.
- Empty input produces no output.
- Malformed input exits with code 2.

## Execution

```json
{
  "build": {
    "command": "dotnet build App.csproj -c Release --nologo"
  },
  "runs": [
    {
      "name": "ordered",
      "command": "dotnet run --project App.csproj -c Release --no-build",
      "timeout_seconds": 30,
      "stdin": "[{\"name\":\"alpha\",\"score\":10},{\"name\":\"beta\",\"score\":30},{\"name\":\"gamma\",\"score\":20}]",
      "checks": [
        {"name": "ordered-exit-code", "type": "exit_code", "exit_code": 0},
        {"name": "ordered-report", "type": "stdout_equals", "value": "beta: 30\ngamma: 20\nalpha: 10"}
      ]
    },
    {
      "name": "ties-and-duplicates",
      "command": "dotnet run --project App.csproj -c Release --no-build",
      "timeout_seconds": 30,
      "stdin": "[{\"name\":\"b\",\"score\":5},{\"name\":\"a\",\"score\":5},{\"name\":\"c\",\"score\":7},{\"name\":\"a\",\"score\":5}]",
      "checks": [
        {"name": "ties-exit-code", "type": "exit_code", "exit_code": 0},
        {"name": "ties-report", "type": "stdout_equals", "value": "c: 7\na: 5\na: 5\nb: 5"}
      ]
    },
    {
      "name": "empty",
      "command": "dotnet run --project App.csproj -c Release --no-build",
      "timeout_seconds": 30,
      "stdin": "",
      "checks": [
        {"name": "empty-exit-code", "type": "exit_code", "exit_code": 0},
        {"name": "empty-output", "type": "stdout_equals", "value": ""}
      ]
    },
    {
      "name": "malformed",
      "command": "dotnet run --project App.csproj -c Release --no-build",
      "timeout_seconds": 30,
      "stdin": "[{\"name\":\"alpha\"}]",
      "checks": [
        {"name": "malformed-exit-code", "type": "exit_code", "exit_code": 2},
        {"name": "malformed-error", "type": "stderr_contains", "value": "invalid input"}
      ]
    }
  ],
  "source_policy": {
    "max_files": 16,
    "max_bytes": 262144,
    "forbid_package_references": true
  }
}
```
