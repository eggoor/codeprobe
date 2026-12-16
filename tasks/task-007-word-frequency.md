---
id: task-007-word-frequency
title: Word frequency report
difficulty: medium-hard
language: csharp
timeout_seconds: 180
---
## Prompt

Create a .NET console application that reads UTF-8 text from standard input, counts words, and writes a frequency report.

A word is a maximal sequence of ASCII letters, digits, and apostrophes. Convert every word to lowercase. Ignore all other characters as separators. Sort the report by descending count and then by ascending word. Write one line per distinct word in the form `word count`.

If the input contains no words, write nothing and exit with code 0.

The project must contain `App.csproj` and `Program.cs`. Use the target framework supplied in the evaluation context and do not reference third-party packages. Do not read from files or the network.

## Requirements

- Read all standard input as UTF-8.
- Extract words made of letters, digits, and apostrophes.
- Compare words case-insensitively by converting them to lowercase.
- Sort by count descending, then word ascending.
- Print `word count` lines only.
- Use only the .NET base class library.

## Acceptance Criteria

- The project builds in Release configuration.
- Repeated words are counted case-insensitively.
- Punctuation separates words.
- Output is deterministically sorted.
- Empty input produces no output.

## Execution

```json
{
  "build": {
    "command": "dotnet build App.csproj -c Release --nologo"
  },
  "runs": [
    {
      "name": "frequency",
      "command": "dotnet run --project App.csproj -c Release --no-build",
      "timeout_seconds": 30,
      "stdin": "the quick brown fox jumps over the lazy dog. The fox!",
      "checks": [
        {"name": "frequency-exit-code", "type": "exit_code", "exit_code": 0},
        {"name": "frequency-report", "type": "stdout_equals", "value": "the 3\nfox 2\nbrown 1\ndog 1\njumps 1\nlazy 1\nover 1\nquick 1"}
      ]
    },
    {
      "name": "empty",
      "command": "dotnet run --project App.csproj -c Release --no-build",
      "timeout_seconds": 30,
      "stdin": ".,;:!?---",
      "checks": [
        {"name": "empty-exit-code", "type": "exit_code", "exit_code": 0},
        {"name": "empty-report", "type": "stdout_equals", "value": ""}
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
