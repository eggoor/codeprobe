---
id: task-005-fizzbuzz
title: FizzBuzz sequence
difficulty: medium
language: csharp
timeout_seconds: 150
---
## Prompt

Create a .NET console application that accepts one non-negative integer `n` as its only command-line argument and prints the numbers from 1 through `n`, one per line, with these substitutions:

- Multiples of both 3 and 5 print `FizzBuzz`.
- Multiples of 3 print `Fizz`.
- Multiples of 5 print `Buzz`.
- All other numbers print their decimal value.

If the argument is missing, is not a non-negative integer, or there is more than one argument, exit with code 2 and print `invalid input` to standard error.

The project must contain `App.csproj` and `Program.cs`. Use the target framework supplied in the evaluation context and do not reference third-party packages.

## Requirements

- Accept exactly one non-negative integer argument.
- Print one line per value from 1 through `n` inclusive.
- Apply the Fizz, Buzz, and FizzBuzz substitutions.
- Reject invalid input with exit code 2 and `invalid input` on standard error.
- Use only the .NET base class library.

## Acceptance Criteria

- The project builds in Release configuration.
- `n = 15` produces the canonical FizzBuzz sequence.
- `n = 0` produces no output and exits successfully.
- Invalid input exits with code 2.

## Execution

```json
{
  "build": {
    "command": "dotnet build App.csproj -c Release --nologo"
  },
  "runs": [
    {
      "name": "fifteen",
      "command": "dotnet run --project App.csproj -c Release --no-build -- 15",
      "timeout_seconds": 30,
      "checks": [
        {"name": "fifteen-exit-code", "type": "exit_code", "exit_code": 0},
        {"name": "fifteen-sequence", "type": "stdout_equals", "value": "1\n2\nFizz\n4\nBuzz\nFizz\n7\n8\nFizz\nBuzz\n11\nFizz\n13\n14\nFizzBuzz"}
      ]
    },
    {
      "name": "zero",
      "command": "dotnet run --project App.csproj -c Release --no-build -- 0",
      "timeout_seconds": 30,
      "checks": [
        {"name": "zero-exit-code", "type": "exit_code", "exit_code": 0},
        {"name": "zero-output", "type": "stdout_equals", "value": ""}
      ]
    },
    {
      "name": "invalid",
      "command": "dotnet run --project App.csproj -c Release --no-build -- -3",
      "timeout_seconds": 30,
      "checks": [
        {"name": "invalid-exit-code", "type": "exit_code", "exit_code": 2},
        {"name": "invalid-error", "type": "stderr_contains", "value": "invalid input"}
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
