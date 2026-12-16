# Task format

A benchmark task is a UTF-8 Markdown file in `tasks/`. The filename stem is the
task ID and must match the front matter `id`. Task files are loaded in
lexicographic filename order, and difficulty must not decrease from one task to
the next.

## File structure

````markdown
---
id: task-002-hello-world
title: Hello world
difficulty: easy
language: csharp
timeout_seconds: 120
---
## Prompt

Create a .NET console application that prints exactly `Hello, World!`.

## Requirements

- Provide a valid `App.csproj` for a console application.
- Print the exact text `Hello, World!`.

## Acceptance Criteria

- The project builds in Release configuration.
- Standard output equals `Hello, World!`.
- The application exits with code 0.

## Execution

```json
{
  "build": {
    "command": "dotnet build App.csproj -c Release --nologo"
  },
  "runs": [
    {
      "name": "hello",
      "command": "dotnet run --project App.csproj -c Release --no-build",
      "timeout_seconds": 30,
      "checks": [
        {"name": "exit-code-zero", "type": "exit_code", "exit_code": 0},
        {"name": "stdout-greeting", "type": "stdout_equals", "value": "Hello, World!"}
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
````

The execution section must contain exactly one fenced JSON block. The JSON
decoder rejects unknown fields.

## Front matter

The front matter is a flat `key: value` block delimited by `---` lines. It is
not full YAML: nested objects and arrays are not supported.

| Key | Required | Description |
|---|---|---|
| `id` | yes | Task ID; must equal the filename stem. |
| `title` | yes | Human-readable title. |
| `difficulty` | yes | One of `trivial`, `easy`, `easy-medium`, `medium`, `medium-hard`, `hard`, `expert`. |
| `language` | yes | Task language; the current catalog uses `csharp`. |
| `timeout_seconds` | yes | Positive build/execution budget in seconds. |
| `description` | no | Short description; defaults to the first prompt paragraph. |

Difficulty weights used by the aggregate score:

| Difficulty | Weight |
|---|---:|
| `trivial` | 1 |
| `easy` | 2 |
| `easy-medium` | 3 |
| `medium` | 4 |
| `medium-hard` | 6 |
| `hard` | 8 |
| `expert` | 10 |

## Markdown sections

| Section | Content |
|---|---|
| `## Prompt` | Exact task statement sent to the model. Required, non-empty. |
| `## Requirements` | Markdown list of functional requirements. Required. |
| `## Acceptance Criteria` | Markdown list used to derive or document checks. Required. |
| `## Execution` | One fenced JSON block. Required. |

The prompt is sent with an appended evaluation context containing the target
framework and exact response format. See `internal/examiner/options.go`.

## Execution JSON

```json
{
  "build": {"command": "dotnet build App.csproj -c Release --nologo"},
  "runs": [
    {
      "name": "run-name",
      "command": "dotnet run --project App.csproj -c Release --no-build",
      "timeout_seconds": 30,
      "stdin": "optional standard input",
      "checks": [
        {"name": "check-name", "type": "exit_code", "exit_code": 0}
      ]
    }
  ],
  "source_policy": {
    "max_files": 16,
    "max_bytes": 262144,
    "forbid_package_references": true,
    "forbidden_patterns": ["Forbidden.Type"]
  }
}
```

- `build.command` is required and runs first in the disposable execution tree.
- `runs` must contain at least one run.
- Each run must have a unique check name within that run.
- `timeout_seconds` on a run defaults to 30 seconds.
- `stdin` is passed verbatim to the process.

## Check types

| Type | Fields | Pass condition |
|---|---|---|
| `exit_code` | `exit_code` | Process exit code equals the expected value (0–255). |
| `stdout_equals` | `value` | Normalized stdout equals the normalized value. |
| `stdout_exact` | `value` | Raw stdout equals the raw value after converting line endings to LF; whitespace and trailing blank lines are preserved. |
| `stdout_contains` | `value` | Normalized stdout contains the value. |
| `stdout_matches` | `value` | Normalized stdout matches the Go regular expression. |
| `stdout_not_contains` | `value` | Normalized stdout does not contain the value. |
| `stderr_equals` | `value` | Normalized stderr equals the normalized value. |
| `stderr_contains` | `value` | Normalized stderr contains the value. |
| `file_exists` | `path` | A regular file exists at the validated relative path. |

Output normalization converts CRLF and CR to LF and trims trailing spaces, tabs,
and newlines from the end of the whole output. It does not trim leading
whitespace, trailing spaces on internal lines, or collapse internal lines.
`stdout_exact` skips that whitespace trimming and compares only after line
endings are converted to LF.

## Source policy

| Field | Default | Meaning |
|---|---:|---|
| `max_files` | 64 | Maximum number of extracted files. |
| `max_bytes` | 4 MiB | Maximum total extracted bytes. |
| `forbid_package_references` | false | Reject `PackageReference`, `ProjectReference`, NuGet references, and similar dependency declarations. |
| `forbidden_patterns` | none | Reject submissions whose text contains any listed pattern. |

Source extraction accepts fenced code blocks with a path in the info string:

````markdown
```csharp file=Program.cs
Console.WriteLine("hello");
```
````

Paths must be relative, clean, forward-slash separated, and must not contain
`..`, NUL, drive separators, `.git`, or `.codeprobe`. Duplicate paths are
rejected. The extracted tree is written to `tasks/<task-id>/code/` exactly as
received; builds run in a separate disposable directory.

## Validation

```sh
codeprobe tasks validate tasks/task-002-hello-world.md
codeprobe tasks list
codeprobe validate
```

`codeprobe validate` checks the whole catalog, including filename/ID matching,
difficulty order, build commands, run commands, duplicate check names, and
source-policy sanity.

## Adding a task

1. Choose the next ID and difficulty. The new task must be at least as hard as
   the previous one in filename order.
2. Write the prompt, requirements, and acceptance criteria.
3. Define deterministic checks and run them locally with
   `codeprobe tasks validate`.
4. Keep the acceptance checks machine-verifiable. Do not award correctness
   based on prose review.
