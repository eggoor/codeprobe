---
id: task-013-task-scheduler
title: Task scheduler
difficulty: expert
language: any
timeout_seconds: 240
---
## Prompt

Create a command-line application that reads a job scheduling problem from standard input and writes a deterministic schedule to standard output.

Input format:
- The first line is `workers W`, where `W` is an integer from 1 to 64.
- Each following line is a job: `name duration [deps]`.
  - `name` matches `[A-Za-z0-9_-]+`.
  - `duration` is an integer from 1 to 1000000.
  - `deps` is `[]` or a comma-separated list of job names inside brackets, for example `[a,b]` (no spaces inside the brackets).
- A job may depend only on names listed in the input.

Scheduling is deterministic list scheduling:
- At time 0, and at each later time when one or more running jobs end, first finish all jobs that end at that time (freeing their workers), then assign ready jobs to free workers.
- A job is ready when all of its dependencies have finished.
- Ready jobs are chosen in order of longest remaining path to the end descending, then by name in ordinal order. The longest remaining path of a job is its own duration plus the maximum longest remaining path of any job that depends on it (or 0 if none).
- Free workers are chosen by lowest worker number first (workers are numbered 1 to W).
- A job assigned at time `t` with duration `d` runs on its worker over `[t, t+d)` and finishes at time `t+d`.

Output:
- For each job print `start end worker name` followed by `\n`, ordered by `start` ascending, then `worker` ascending.
- Then print `makespan M` followed by `\n`, where `M` is the maximum end time (or 0 if there are no jobs).

If there is a dependency cycle, do not print a schedule. Instead print `cycle: ` followed by the sorted names (ordinal order) of all jobs that cannot be completed, separated by a single space, followed by `\n`, and exit with code 3. A job cannot be completed if it is in a cycle or depends transitively on a job that cannot be completed.

If the input is malformed, `W` is outside 1..64, a job name is duplicated, or a dependency names an unknown job, print `invalid input` to standard error and exit with code 2. On invalid input produce nothing on standard output.

## Requirements

- Provide a complete, self-contained submission that can be built and executed.
- Read all of standard input as UTF-8.
- Parse the `workers` line and job lines in the format above.
- Implement the deterministic list scheduling rules exactly as stated.
- Compute longest remaining path using job durations (a job's own duration plus the maximum over dependents).
- Break ties by name in ordinal order and assign the lowest-numbered free worker first.
- Output `start end worker name` lines ordered by start then worker, then `makespan M`.
- If no jobs are present, print `makespan 0`.
- On a cycle print `cycle: ` plus the sorted names of all jobs that cannot be completed and exit with code 3.
- On invalid input print `invalid input` to standard error, exit with code 2, and produce nothing on standard output.
- Do not depend on third-party packages or external services.

## Acceptance Criteria

- The submission builds successfully.
- Schedules follow the stated event order, readiness, priority, and worker assignment rules.
- Output ordering and format match exactly.
- Cycles report all uncompletable jobs in sorted order and exit with code 3.
- Invalid input is rejected with exit code 2 and `invalid input` on standard error.

## Execution

```json
{
  "runs": [
    {
      "name": "diamond",
      "timeout_seconds": 30,
      "stdin": "workers 2\na 3 []\nb 2 [a]\nc 1 [a]\nd 2 [b,c]\n",
      "checks": [
        {"name": "diamond-exit-code", "type": "exit_code", "exit_code": 0},
        {"name": "diamond-output", "type": "stdout_equals", "value": "0 3 1 a\n3 5 1 b\n3 4 2 c\n5 7 1 d\nmakespan 7\n"}
      ]
    },
    {
      "name": "priority-and-workers",
      "timeout_seconds": 30,
      "stdin": "workers 3\ntask3 2 []\ntask1 1 []\ntask2 1 []\ntask4 1 [task1]\n",
      "checks": [
        {"name": "priority-exit-code", "type": "exit_code", "exit_code": 0},
        {"name": "priority-output", "type": "stdout_equals", "value": "0 1 1 task1\n0 2 2 task3\n0 1 3 task2\n1 2 1 task4\nmakespan 2\n"}
      ]
    },
    {
      "name": "simultaneous-finish",
      "timeout_seconds": 30,
      "stdin": "workers 2\na 2 []\nb 2 []\nc 1 [a,b]\nd 1 [c]\n",
      "checks": [
        {"name": "simultaneous-exit-code", "type": "exit_code", "exit_code": 0},
        {"name": "simultaneous-output", "type": "stdout_equals", "value": "0 2 1 a\n0 2 2 b\n2 3 1 c\n3 4 1 d\nmakespan 4\n"}
      ]
    },
    {
      "name": "cycle",
      "timeout_seconds": 30,
      "stdin": "workers 2\na 1 [b]\nb 1 [a]\nc 1 []\n",
      "checks": [
        {"name": "cycle-exit-code", "type": "exit_code", "exit_code": 3},
        {"name": "cycle-output", "type": "stdout_equals", "value": "cycle: a b\n"}
      ]
    },
    {
      "name": "cycle-with-dependents",
      "timeout_seconds": 30,
      "stdin": "workers 1\na 1 [c]\nb 2 []\nc 1 [a]\nd 1 [a]\ne 1 [d]\n",
      "checks": [
        {"name": "cycle-dependents-exit-code", "type": "exit_code", "exit_code": 3},
        {"name": "cycle-dependents-output", "type": "stdout_equals", "value": "cycle: a c d e\n"}
      ]
    },
    {
      "name": "no-jobs",
      "timeout_seconds": 30,
      "stdin": "workers 3\n",
      "checks": [
        {"name": "no-jobs-exit-code", "type": "exit_code", "exit_code": 0},
        {"name": "no-jobs-output", "type": "stdout_equals", "value": "makespan 0\n"}
      ]
    },
    {
      "name": "invalid-unknown-dependency",
      "timeout_seconds": 30,
      "stdin": "workers 1\na 1 [missing]\n",
      "checks": [
        {"name": "invalid-unknown-exit-code", "type": "exit_code", "exit_code": 2},
        {"name": "invalid-unknown-stderr", "type": "stderr_contains", "value": "invalid input"}
      ]
    },
    {
      "name": "invalid-malformed-line",
      "timeout_seconds": 30,
      "stdin": "workers 2\na 1 []\nb two [a]\n",
      "checks": [
        {"name": "invalid-malformed-exit-code", "type": "exit_code", "exit_code": 2},
        {"name": "invalid-malformed-stderr", "type": "stderr_contains", "value": "invalid input"},
        {"name": "invalid-malformed-output", "type": "stdout_equals", "value": ""}
      ]
    },
    {
      "name": "invalid-duplicate",
      "timeout_seconds": 30,
      "stdin": "workers 2\na 1 []\na 2 []\n",
      "checks": [
        {"name": "invalid-duplicate-exit-code", "type": "exit_code", "exit_code": 2},
        {"name": "invalid-duplicate-stderr", "type": "stderr_contains", "value": "invalid input"}
      ]
    },
    {
      "name": "invalid-malformed",
      "timeout_seconds": 30,
      "stdin": "workers 0\n",
      "checks": [
        {"name": "invalid-malformed-exit-code", "type": "exit_code", "exit_code": 2},
        {"name": "invalid-malformed-stderr", "type": "stderr_contains", "value": "invalid input"}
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
