# Execution backends

Generated model code is untrusted. With Docker, CodeProbe never builds or runs
it directly on the host. All build and run commands go through an isolated
backend; the Docker backend enforces the strongest limits. The optional macOS
`sandbox-exec` backend runs commands directly on the host under a deprecated
Seatbelt profile with broad process and Mach-service allowances, so it is a
compatibility fallback rather than a security boundary for hostile code.

Two backends are implemented:

| Backend | Selection | Platform |
|---|---|---|
| Docker | `--backend docker` or `--backend auto` | Any host with a working Docker CLI |
| sandbox-exec | `--backend sandbox-exec` | macOS only |

`auto` means Docker. It fails with a descriptive error when Docker is not
available; the deprecated macOS compatibility backend must be requested
explicitly.

## Execution flow

For every task attempt:

1. The model response is parsed into fenced code blocks with `file=` paths.
2. Source policy checks run before anything is written: path safety, duplicate
   paths, file count, total bytes, forbidden patterns, and dependency
   references when configured.
3. Files are written to `tasks/<task-id>/code/` exactly as received.
4. A disposable execution tree is created outside the run directory and the
   submitted files are copied into it.
5. The build command and each run command execute in that tree through the
   selected backend. The selected stack adapter supplies these commands; the
   task supplies only program arguments (`args`).
6. Deterministic checks inspect exit codes, normalized output, and files in the
   execution tree.
7. The execution tree is removed. `code/` remains the pristine submission.

The temporary tree also keeps the submitted `code/` directory pristine.

## Stack commands

The stack adapter supplies the trusted build and run commands. Neutral tasks
provide only `args`; raw `build`/`command` in a task definition is allowed only
with an explicit `stack_id`.

| Stack | Build command | Run command |
|---|---|---|
| `python` (`python@3.12`) | `python3 -S -B -c <shell-quoted script that compile()s every .py file>` | `python3 -S -B main.py` (+ shell-quoted `args`) |
| `csharp-dotnet` (`csharp-dotnet@net10.0`) | `dotnet build App.csproj -c Release --nologo` | `dotnet run --project App.csproj -c Release --no-build` (+ `--` and shell-quoted `args` when present) |

## Shared limits

| Limit | Default | Behavior |
|---|---:|---|
| Timeout | 2 minutes per command | Process group is killed; the result is marked `timed_out`. |
| Output | 4 MiB stdout and 4 MiB stderr | Further output is discarded and marked truncated. |
| Task build timeout | `timeout_seconds` from the task | Overrides the per-command default. |
| Task run timeout | `timeout_seconds` on the run, or 30 seconds | Overrides the per-command default. |

The runner uses a minimal environment (`PATH`, `LANG=C`, `LC_ALL=C`, `TZ=UTC`,
`TERM=dumb`, `NO_COLOR=1`, .NET telemetry opt-outs) and a bounded process wait
after kill. Peak memory is recorded from process resource usage when the
platform exposes it.

For .NET builds the runner also sets `DOTNET_CLI_USE_MSBUILD_SERVER=0`,
`MSBUILDDISABLENODEREUSE=1`, and `UseSharedCompilation=false` so that no build
server or shared compiler process outlives a submission's build or influences
another, and builds do not wait for a server the sandbox blocks.

## Docker backend

The Docker backend executes each command in a fresh container:

- `--network none`
- read-only root filesystem
- all Linux capabilities dropped
- `no-new-privileges`
- non-root user matching the host UID/GID on Unix
- CPU, memory, and PID limits
- the execution tree bind-mounted read-write at the working directory
- the configured SDK image, default `mcr.microsoft.com/dotnet/sdk:10.0`

The image must contain the selected target framework's SDK. Pull it before a
run if it is not already present. Docker backend preflight checks the CLI and
daemon before any model prompt is sent.

The Docker backend is implemented but could not be exercised on the macOS
development host that produced this repository. Treat the first Docker run on a
new host as a preflight check.

## sandbox-exec backend (macOS compatibility)

The macOS backend uses `/usr/bin/sandbox-exec` with a generated SBPL profile:

- default deny,
- network denied,
- reads allowed from the listed system directories, the .NET installation, and
  the workspace; file metadata (stat-style information) is readable globally,
- writes allowed only inside the workspace and `/dev`,
- all process operations, Mach service lookups, `sysctl-read`, and POSIX shared
  memory allowed (not a strong boundary against hostile code),
- `ulimit -t` bounds CPU time per process to the command timeout plus 5 seconds,
  and `ulimit -f` bounds each file to 1 GiB (2,097,152 512-byte blocks),
- `HOME`, `TMPDIR`, `NUGET_PACKAGES`, and XDG directories are redirected inside
  the workspace.

It runs commands directly on the host and does **not** enforce memory, CPU-core,
or PID limits. The CPU-time and file-size limits apply per process or per file,
not as an aggregate cap over child processes; spawned children inherit the
same limits. It is deprecated by Apple and is a compatibility fallback for
hosts without Docker, not the recommended sandbox for untrusted code.

## Source extraction

Accepted response format:

````markdown
```csharp file=Program.cs
Console.WriteLine("hello");
```
````

Rules:

- The info string must contain `file=<relative-path>`.
- Paths are slash-separated, clean, and relative.
- Absolute paths, `..`, NUL bytes, drive/stream separators, empty segments,
  `.git`, and `.codeprobe` are rejected.
- Duplicate paths are rejected.
- Only fenced code blocks are extracted; prose outside them is ignored.
- The source policy defaults to 64 files and 4 MiB total; tasks may tighten it.
- When `forbid_package_references` is set, `PackageReference`,
  `ProjectReference`, and similar dependency declarations are rejected.

Rejected submissions produce no build. The task fails with the appropriate
failure category (`invalid_response`, `build_error`, or `other`) and the reason
is written to `notes.md`.

## Failure handling

A non-zero process exit is a normal result, not a backend error. Backend and
harness errors abort the task and are recorded as infrastructure errors.

Model failures, such as context-length errors, request timeouts, and malformed
or refused submissions, are scored as task failures and are never retried.
Retryable inference failures (for example rate limits and transient server or
transport errors) are retried up to 3 times after 5, 15, and 45 seconds.
Non-retryable configuration errors, such as authentication failures, an unknown
model, or an invalid or unsupported request, are not retried. Retries are
counted in `run.json.reliability.retries`.

A persistent infrastructure failure stops the run with status `failed`; the
affected task is not scored as a model failure, and no model score is recorded.

## Adding another backend

Implement `execution.Backend`:

```go
type Backend interface {
    Name() string
    Check(ctx context.Context) error
    Details() map[string]string
    Execute(ctx context.Context, spec CommandSpec) (Result, error)
}
```

`Check` must not require a model response. `Details` must honestly describe
which guarantees are enforced. `Execute` must return a `Result` for normal
process exits and reserve its error return for harness failures.
