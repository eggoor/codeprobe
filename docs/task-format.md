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
language: any
timeout_seconds: 120
---
## Prompt

Create a command-line application that prints exactly `Hello, World!`.

## Requirements

- Provide a complete, self-contained submission.
- Print the exact text `Hello, World!`.

## Acceptance Criteria

- Standard output equals `Hello, World!`.
- The application exits with code 0.

## Execution

```json
{
  "runs": [
    {
      "name": "hello",
      "timeout_seconds": 30,
      "checks": [
        {"name": "exit-code-zero", "type": "exit_code", "exit_code": 0},
        {"name": "stdout-greeting", "type": "stdout_exact", "value": "Hello, World!\n"}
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
| `language` | yes | Human-readable language label (the current bundled catalog uses `any`). |
| `timeout_seconds` | yes | Positive execution budget in seconds. |
| `description` | no | Short description; defaults to the first prompt paragraph. |
| `stack_id` | no | Explicit stack ID (canonical ID). Omit (or `auto`) for automatic stack selection. Must be either `python-cpython` or `csharp-dotnet`. |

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
| `## Starter Files` | Optional fenced file blocks seeded into the workspace before the model runs. |

The prompt is sent with an appended evaluation context containing the target
stack and exact response format.

## Execution JSON

```json
{
  "runs": [
    {
      "name": "run-name",
      "args": ["arg1", "arg2"],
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

- `runs` must contain at least one run.
- `args` is an array of program arguments passed to the submission. Omit `args`
  when the run takes no arguments.
- `build` and raw `command` are optional and may be used only when the task has
  an explicit `stack_id`. Neutral tasks (no explicit `stack_id`) must not
  contain a raw `command` or a `build` command; the selected stack adapter
  supplies the build and run commands.
- Each run must have a unique check name within that run.
- `timeout_seconds` on a run defaults to 30 seconds.
- `stdin` is passed verbatim to the process.

## Starter Files

An optional `## Starter Files` section contains fenced code blocks. Each block's
info string declares the target stack and file path:

````markdown
## Starter Files

```python stack=python-cpython file=main.py
def solve():
    ...
```
````

Fence attributes:

- `stack` (required): canonical stack ID the starter file applies to. Must be either `python-cpython` or `csharp-dotnet`.
- `file` (required): relative, clean, forward-slash path for the file.

Starter files are shown to the model as part of the task context and are merged
into the workspace before the model starts working (the model's submitted files
take precedence over starter files at the same path). A task that declares
starter files only applies to stacks that have starter files declared.

Starter file content may contain the literal token `@TARGET_FRAMEWORK@`. When
the resolved stack has a framework version, CodeProbe replaces that token with
the framework version (for example `net10.0`) in both the prompt and the
workspace copy; when the stack has no framework the content is left unchanged.

## Which tasks apply to which stack

- A task with no `stack_id` and no starter files applies to any supported stack
  (`auto` selection).
- A task with an explicit `stack_id` applies only to that stack.
- A task with starter files applies only to stacks that have starter files
  declared for that task.
- An explicit `stack_id` or a starter-file stack must be a registered built-in
  stack.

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
| `forbid_package_references` | false | Reject package/project/dependency reference declarations for the active stack. |
| `forbidden_patterns` | none | Reject submissions whose text contains any listed pattern. |

Source extraction accepts fenced code blocks with a path in the info string:

````markdown
```python file=main.py
print("hello")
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
difficulty order, neutral format rules (raw `command`/`build` require an
explicit `stack_id`), registered stack IDs, duplicate check names, and
source-policy sanity.

## Adding a task

1. Choose the next ID and difficulty. The new task must be at least as hard as
   the previous one in filename order.
2. Write the prompt, requirements, and acceptance criteria.
3. Define deterministic checks and run them locally with
   `codeprobe tasks validate`.
4. Keep the acceptance checks machine-verifiable. Do not award correctness
   based on prose review.

## Reference solutions

`internal/examiner/testdata/solutions/` contains one reference solution per
bundled task and supported stack:

```text
internal/examiner/testdata/solutions/<task-id>/<stack-id>/<files...>
```

For example, `task-005-fizzbuzz/python-cpython/main.py` or
`task-005-fizzbuzz/csharp-dotnet/{App.csproj,Program.cs}`.

Reference solutions are straightforward, correct submissions used by the
examiner tests to prove the task contract is satisfiable. A C# `App.csproj`
uses the literal token `@TARGET_FRAMEWORK@` in place of a concrete target
framework; the test replaces it with the installed framework before building.
