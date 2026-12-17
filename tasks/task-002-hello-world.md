---
id: task-002-hello-world
title: Hello world
difficulty: easy
language: any
timeout_seconds: 120
---
## Prompt

Create a command-line application that prints exactly `Hello, World!` followed by a newline.

## Requirements

- Provide a complete, self-contained submission that can be built and executed.
- Print the exact text `Hello, World!` followed by a newline.
- Terminate with exit code 0.
- Do not depend on third-party packages or external services.

## Acceptance Criteria

- The submission builds successfully.
- Standard output is exactly `Hello, World!` followed by a newline.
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
