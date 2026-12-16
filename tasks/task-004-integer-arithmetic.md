---
id: task-004-integer-arithmetic
title: Integer arithmetic report
difficulty: easy-medium
language: csharp
timeout_seconds: 150
---
## Prompt

Create a .NET console application that accepts exactly two integer command-line arguments and prints four lines describing their sum, difference, product, and integer quotient:

```
<a> + <b> = <sum>
<a> - <b> = <difference>
<a> * <b> = <product>
<a> / <b> = <quotient>
```

The quotient must use C# integer division semantics and therefore truncate toward zero. For example, `-9 / 2` is `-4`.

If the arguments are missing, are not integers, or the second argument is zero, the program must exit with code 2 and print `invalid arguments` to standard error.

The project must contain `App.csproj` and `Program.cs`. Use the target framework supplied in the evaluation context and do not reference third-party packages.

## Requirements

- Parse exactly two integers from the command line.
- Print the four required lines using the exact spacing shown above.
- Use truncating integer division.
- Report invalid input with exit code 2 and `invalid arguments` on standard error.
- Use only the .NET base class library.

## Acceptance Criteria

- The project builds in Release configuration.
- Positive operands produce the required report.
- Negative operands use truncating integer division.
- Invalid input exits with code 2.

## Execution

```json
{
  "build": {
    "command": "dotnet build App.csproj -c Release --nologo"
  },
  "runs": [
    {
      "name": "positive",
      "command": "dotnet run --project App.csproj -c Release --no-build -- 17 5",
      "timeout_seconds": 30,
      "checks": [
        {"name": "positive-exit-code", "type": "exit_code", "exit_code": 0},
        {"name": "positive-report", "type": "stdout_equals", "value": "17 + 5 = 22\n17 - 5 = 12\n17 * 5 = 85\n17 / 5 = 3"}
      ]
    },
    {
      "name": "negative",
      "command": "dotnet run --project App.csproj -c Release --no-build -- -9 2",
      "timeout_seconds": 30,
      "checks": [
        {"name": "negative-exit-code", "type": "exit_code", "exit_code": 0},
        {"name": "negative-report", "type": "stdout_equals", "value": "-9 + 2 = -7\n-9 - 2 = -11\n-9 * 2 = -18\n-9 / 2 = -4"}
      ]
    },
    {
      "name": "divide-by-zero",
      "command": "dotnet run --project App.csproj -c Release --no-build -- 8 0",
      "timeout_seconds": 30,
      "checks": [
        {"name": "zero-exit-code", "type": "exit_code", "exit_code": 2},
        {"name": "zero-error", "type": "stderr_contains", "value": "invalid arguments"}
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
