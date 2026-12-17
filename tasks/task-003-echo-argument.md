---
id: task-003-echo-argument
title: Echo a command-line argument
difficulty: easy
language: any
timeout_seconds: 120
---
## Prompt

Create a command-line application that prints the first command-line argument followed by a newline.

If no argument is supplied, the program must exit with code 2 and print `missing argument` to standard error. If more than one argument is supplied, print only the first one.

## Requirements

- Provide a complete, self-contained submission that can be built and executed.
- Print the first argument followed by a newline when one is supplied.
- Print `missing argument` to standard error and exit with code 2 when no argument is supplied.
- Do not modify the argument text.
- Do not depend on third-party packages or external services.

## Acceptance Criteria

- The submission builds successfully.
- A supplied argument is echoed exactly.
- The missing-argument case exits with code 2 and writes the required error.

## Execution

```json
{
  "build": {
    "command": "dotnet build App.csproj -c Release --nologo"
  },
  "runs": [
    {
      "name": "with-argument",
      "command": "dotnet run --project App.csproj -c Release --no-build -- \"benchmark probe\"",
      "timeout_seconds": 30,
      "checks": [
        {"name": "exit-code-zero", "type": "exit_code", "exit_code": 0},
        {"name": "echoed-argument", "type": "stdout_equals", "value": "benchmark probe"}
      ]
    },
    {
      "name": "missing-argument",
      "command": "dotnet run --project App.csproj -c Release --no-build",
      "timeout_seconds": 30,
      "checks": [
        {"name": "missing-argument-exit-code", "type": "exit_code", "exit_code": 2},
        {"name": "missing-argument-stderr", "type": "stderr_contains", "value": "missing argument"}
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
