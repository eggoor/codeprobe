---
id: task-001-minimal-noop
title: Minimal no-op console application
difficulty: trivial
language: any
timeout_seconds: 120
---
## Prompt

Create the smallest possible command-line application that does nothing. When executed, it must terminate immediately with exit code 0 and must not write anything to standard output or standard error.

## Requirements

- Provide a complete, self-contained submission that can be built and executed.
- Exit immediately with code 0.
- Produce no standard output.
- Produce no standard error.
- Do not depend on third-party packages or external services.

## Acceptance Criteria

- The submission builds successfully.
- Running the application exits with code 0.
- Standard output is empty.
- Standard error is empty.

## Execution

```json
{
  "build": {
    "command": "dotnet build App.csproj -c Release --nologo"
  },
  "runs": [
    {
      "name": "noop",
      "command": "dotnet run --project App.csproj -c Release --no-build",
      "timeout_seconds": 30,
      "checks": [
        {"name": "exit-code-zero", "type": "exit_code", "exit_code": 0},
        {"name": "stdout-empty", "type": "stdout_equals", "value": ""},
        {"name": "stderr-empty", "type": "stderr_equals", "value": ""}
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
