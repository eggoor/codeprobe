---
id: task-009-fix-interval-merge
title: Fix interval merge
difficulty: hard
language: any
timeout_seconds: 180
---
## Prompt

Fix the provided command-line application so that it merges integer intervals read from standard input.

The input contains one interval per line in the form `start end`, where `start` and `end` are integers separated by a single space and `start <= end`. Blank lines are ignored.

Write the merged intervals to standard output in ascending order of start, one per line in the form `start end`. Two intervals are merged when they overlap or when they touch at an endpoint. For example, `1 3` and `3 5` merge into `1 5`. Intervals that do not share a point are not merged. For example, `1 2` and `3 4` remain separate.

If there is no input after ignoring blank lines, print nothing and exit with code 0.

If a line is malformed, or if `start > end`, exit with code 2 and print `invalid input` to standard error.

The provided program is intended to solve this problem but contains several defects. Fix it so that it satisfies the behavior described above.

## Requirements

- Use the provided starter files as the starting point and fix their defects.
- Provide a complete, self-contained submission that can be built and executed.
- Read all standard input as UTF-8.
- Treat each non-empty line as one interval in the form `start end` (two integers separated by a single space).
- Ignore blank lines.
- Merge intervals that overlap or touch at an endpoint.
- Do not merge intervals that do not share a point.
- Write merged intervals in ascending order of start, one per line as `start end`.
- Print nothing and exit with code 0 when there are no intervals.
- On malformed input or `start > end`, exit with code 2 and print `invalid input` to standard error.
- Do not depend on third-party packages or external services.

## Acceptance Criteria

- The submission builds successfully.
- Intervals are merged correctly, including touching endpoints.
- Contained intervals do not shrink the merged result.
- Intervals are ordered by numeric start value.
- Blank lines are ignored and empty input produces no output.
- Malformed input and reversed intervals exit with code 2.

## Starter Files

```python stack=python-cpython file=main.py
import sys


def main():
    intervals = []
    for line in sys.stdin:
        line = line.rstrip("\n").rstrip("\r")
        if line.strip() == "":
            continue
        parts = line.split(" ")
        if len(parts) != 2:
            print("invalid input", file=sys.stderr)
            raise SystemExit(2)
        try:
            start = int(parts[0])
            end = int(parts[1])
        except ValueError:
            print("invalid input", file=sys.stderr)
            raise SystemExit(2)
        intervals.append((start, end))

    intervals.sort(key=lambda x: (str(x[0]), str(x[1])))

    merged = []
    for start, end in intervals:
        if not merged:
            merged.append([start, end])
            continue
        last = merged[-1]
        if start < last[1]:
            last[1] = end
        else:
            merged.append([start, end])

    for start, end in merged:
        print(f"{start} {end}")


if __name__ == "__main__":
    main()
```

```xml stack=csharp-dotnet file=App.csproj
<Project Sdk="Microsoft.NET.Sdk">
  <PropertyGroup>
    <OutputType>Exe</OutputType>
    <TargetFramework>@TARGET_FRAMEWORK@</TargetFramework>
    <ImplicitUsings>enable</ImplicitUsings>
    <Nullable>enable</Nullable>
  </PropertyGroup>
</Project>
```

```csharp stack=csharp-dotnet file=Program.cs
var intervals = new List<(long Start, long End)>();
string? line;
while ((line = Console.In.ReadLine()) != null)
{
    if (string.IsNullOrWhiteSpace(line))
    {
        continue;
    }

    string[] parts = line.Split(' ');
    if (parts.Length != 2)
    {
        Console.Error.WriteLine("invalid input");
        return 2;
    }

    if (!long.TryParse(parts[0], System.Globalization.NumberStyles.Integer, System.Globalization.CultureInfo.InvariantCulture, out long start)
        || !long.TryParse(parts[1], System.Globalization.NumberStyles.Integer, System.Globalization.CultureInfo.InvariantCulture, out long end))
    {
        Console.Error.WriteLine("invalid input");
        return 2;
    }

    intervals.Add((start, end));
}

intervals.Sort((a, b) =>
{
    int byStart = string.CompareOrdinal(a.Start.ToString(System.Globalization.CultureInfo.InvariantCulture), b.Start.ToString(System.Globalization.CultureInfo.InvariantCulture));
    if (byStart != 0)
    {
        return byStart;
    }

    return string.CompareOrdinal(a.End.ToString(System.Globalization.CultureInfo.InvariantCulture), b.End.ToString(System.Globalization.CultureInfo.InvariantCulture));
});

var merged = new List<(long Start, long End)>();
foreach (var interval in intervals)
{
    if (merged.Count == 0)
    {
        merged.Add(interval);
        continue;
    }

    var last = merged[merged.Count - 1];
    if (interval.Start < last.End)
    {
        merged[merged.Count - 1] = (last.Start, interval.End);
    }
    else
    {
        merged.Add(interval);
    }
}

foreach (var interval in merged)
{
    Console.WriteLine($"{interval.Start.ToString(System.Globalization.CultureInfo.InvariantCulture)} {interval.End.ToString(System.Globalization.CultureInfo.InvariantCulture)}");
}

return 0;
```

## Execution

```json
{
  "runs": [
    {
      "name": "numeric-sort",
      "timeout_seconds": 30,
      "stdin": "2 3\n10 11\n",
      "checks": [
        {"name": "numeric-sort-exit", "type": "exit_code", "exit_code": 0},
        {"name": "numeric-sort-output", "type": "stdout_equals", "value": "2 3\n10 11"}
      ]
    },
    {
      "name": "contained",
      "timeout_seconds": 30,
      "stdin": "1 5\n2 3\n",
      "checks": [
        {"name": "contained-exit", "type": "exit_code", "exit_code": 0},
        {"name": "contained-output", "type": "stdout_equals", "value": "1 5"}
      ]
    },
    {
      "name": "touching-and-separate",
      "timeout_seconds": 30,
      "stdin": "1 3\n3 5\n7 8\n9 10\n",
      "checks": [
        {"name": "touching-exit", "type": "exit_code", "exit_code": 0},
        {"name": "touching-output", "type": "stdout_equals", "value": "1 5\n7 8\n9 10"}
      ]
    },
    {
      "name": "blank-lines-and-empty",
      "timeout_seconds": 30,
      "stdin": "\n\n",
      "checks": [
        {"name": "empty-exit", "type": "exit_code", "exit_code": 0},
        {"name": "empty-output", "type": "stdout_equals", "value": ""}
      ]
    },
    {
      "name": "overlap-merge",
      "timeout_seconds": 30,
      "stdin": "8 9\n1 4\n2 6\n",
      "checks": [
        {"name": "overlap-exit", "type": "exit_code", "exit_code": 0},
        {"name": "overlap-output", "type": "stdout_equals", "value": "1 6\n8 9"}
      ]
    },
    {
      "name": "reject-reversed",
      "timeout_seconds": 30,
      "stdin": "1 2\n5 2\n",
      "checks": [
        {"name": "reversed-exit", "type": "exit_code", "exit_code": 2},
        {"name": "reversed-error", "type": "stderr_contains", "value": "invalid input"}
      ]
    },
    {
      "name": "malformed",
      "timeout_seconds": 30,
      "stdin": "1 2 3\n",
      "checks": [
        {"name": "malformed-exit", "type": "exit_code", "exit_code": 2},
        {"name": "malformed-error", "type": "stderr_contains", "value": "invalid input"}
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
