---
id: task-002-hello-world
title: Hello world
difficulty: easy
language: csharp
timeout_seconds: 120
---
## Prompt

Create a .NET console application that prints exactly `Hello, World!` followed by a newline.

The project must contain `App.csproj` and `Program.cs`. Use the target framework supplied in the evaluation context and do not reference third-party packages.

## Requirements

- Provide a valid `App.csproj` for a console application.
- Print the exact text `Hello, World!`.
- Terminate with exit code 0.
- Use only the .NET base class library.

## Acceptance Criteria

- The project builds in Release configuration.
- Standard output contains exactly `Hello, World!`.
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
