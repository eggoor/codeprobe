---
id: task-001-minimal-noop
title: Minimal no-op console application
difficulty: trivial
language: csharp
timeout_seconds: 120
---
## Prompt

Create the smallest possible .NET console application. The project must contain exactly the files needed to build and run: `App.csproj` and `Program.cs`.

The application must terminate immediately with exit code 0 and must not write anything to standard output or standard error.

Use the target framework supplied in the evaluation context. Do not reference third-party packages.

## Requirements

- Provide a valid `App.csproj` for a console application.
- Provide a `Program.cs` with an entry point.
- Exit immediately with code 0.
- Produce no standard output.
- Use only the .NET base class library.

## Acceptance Criteria

- The project restores and builds in Release configuration.
- Running the application exits with code 0.
- Standard output is empty.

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
