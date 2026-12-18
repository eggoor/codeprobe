# Tasks

Benchmark tasks are Markdown files with simple front matter. Each task contains
`## Prompt`, `## Requirements`, `## Acceptance Criteria`, and `## Execution`
sections; the execution section holds one fenced JSON block with the build
command, run commands, deterministic checks, and source policy.

The bundled catalog goes from trivial to expert:

| Task | Difficulty |
|---|---|
| `task-001-minimal-noop` | trivial |
| `task-002-hello-world` | easy |
| `task-003-echo-argument` | easy |
| `task-004-integer-arithmetic` | easy-medium |
| `task-005-fizzbuzz` | medium |
| `task-006-factorial` | medium |
| `task-007-word-frequency` | medium-hard |
| `task-008-json-scoreboard` | hard |
| `task-009-fix-interval-merge` | hard |
| `task-010-extend-inventory` | hard |
| `task-011-refactor-report` | expert |
| `task-012-expression-evaluator` | expert |
| `task-013-task-scheduler` | expert |

Task IDs must match filenames, and difficulty must not decrease as IDs
increase. Validate changes with:

```sh
codeprobe tasks validate tasks/*.md
codeprobe validate
```

See [../docs/task-format.md](../docs/task-format.md) for the full format and
check types.
