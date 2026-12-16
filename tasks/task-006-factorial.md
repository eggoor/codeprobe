---
id: task-006-factorial
title: Factorial
difficulty: medium
language: csharp
timeout_seconds: 150
---
## Prompt

Create a .NET console application that accepts one integer `n` from 0 through 20 as its only command-line argument and prints `n!` as a decimal number.

`0!` is `1`. Use an unsigned 64-bit integer for the computation. If the argument is missing, is not an integer, is outside the range 0 through 20, or there is more than one argument, exit with code 2 and print `invalid input` to standard error.

The project must contain `App.csproj` and `Program.cs`. Use the target framework supplied in the evaluation context and do not reference third-party packages.

## Requirements

- Accept exactly one integer argument in the range 0 through 20.
- Compute the factorial iteratively or recursively without external libraries.
- Print only the decimal result followed by a newline.
- Reject invalid input with exit code 2 and `invalid input` on standard error.
- Use only the .NET base class library.

## Acceptance Criteria

- The project builds in Release configuration.
- `0!` prints `1`.
- `20!` prints `2432902008176640000`.
- Out-of-range or missing input exits with code 2.

## Execution

```json
{
  "build": {
    "command": "dotnet build App.csproj -c Release --nologo"
  },
  "runs": [
    {
      "name": "zero",
      "command": "dotnet run --project App.csproj -c Release --no-build -- 0",
      "timeout_seconds": 30,
      "checks": [
        {"name": "zero-exit-code", "type": "exit_code", "exit_code": 0},
        {"name": "zero-factorial", "type": "stdout_equals", "value": "1"}
      ]
    },
    {
      "name": "twenty",
      "command": "dotnet run --project App.csproj -c Release --no-build -- 20",
      "timeout_seconds": 30,
      "checks": [
        {"name": "twenty-exit-code", "type": "exit_code", "exit_code": 0},
        {"name": "twenty-factorial", "type": "stdout_equals", "value": "2432902008176640000"}
      ]
    },
    {
      "name": "out-of-range",
      "command": "dotnet run --project App.csproj -c Release --no-build -- 21",
      "timeout_seconds": 30,
      "checks": [
        {"name": "range-exit-code", "type": "exit_code", "exit_code": 2},
        {"name": "range-error", "type": "stderr_contains", "value": "invalid input"}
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
