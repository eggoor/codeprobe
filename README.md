# CodeProbe

Open-source benchmark harness for evaluating how well language models perform
in software development, how quickly an inference server serves them, and how
reproducible the whole measurement is.

CodeProbe sends each model a catalog of tasks, extracts the returned project,
builds and runs it in a disposable execution workspace through the selected
backend, evaluates deterministic acceptance checks, and writes a self-contained
result directory with metadata, raw evidence, timings, scores, and a human-readable report.

## What it measures

- **Coding performance**: deterministic acceptance checks, build success,
  output correctness, edge cases, code-quality signals, and runtime efficiency.
- **Metadata completeness**: environment, model, and inference-server facts,
  including explicit `null` values with reasons when a value cannot be observed.
- **Run quality**: timing completeness, environment control, reproducibility,
  reliability, and artifact completeness.
- **Inference performance**: prompt-reading speed, generation speed, time to
  first token, inter-token latency, token accounting, and request reliability.

Model quality is scored only from the submitted code. Metadata completeness and
run quality are diagnostics that determine confidence; they are not added to
the model score.

## Requirements

- Go 1.27 or newer.
- .NET 10 LTS SDK for the default evaluation profile (`net10.0`). Use
  `--target-framework` to test a different installed framework. Before any
  prompt is sent to the model, the run builds and runs a small known-good
  program with the chosen backend and target framework, and stops if that
  preflight fails.
- Docker for isolated execution. Docker is the default backend.
- On macOS, `/usr/bin/sandbox-exec` is available as an explicit compatibility
  backend. It runs commands directly on the host with broad process and Mach
  access, denies network and writes outside the workspace, has global
  file-metadata reads, uses per-process CPU-time and per-file size `ulimit`
  caps, and cannot enforce memory, CPU-core or PID limits. Prefer Docker for
  untrusted code.

## Build

```sh
go build ./cmd/codeprobe
go test ./...
go vet ./...
```

Release builds inject version metadata:

```sh
scripts/build.sh          # dist/codeprobe with version, commit and date
scripts/release.sh        # cross-compiled archives for linux, macOS and Windows
```

## Quick start

1. Register a model by creating a directory under `models/`. The directory name
   is the CodeProbe model name used in results:

   ```sh
   mkdir -p models/my-model
   ```

2. Configure the endpoint, either once for all models:

   ```sh
   echo 'http://127.0.0.1:8080/v1' > models/url.txt
   ```

   or per model in `models/my-model/model.json`:

   ```json
   {
     "name": "my-model",
     "provider": "openai-compatible",
     "model_id": "my-model",
     "base_url": "http://127.0.0.1:8080/v1",
     "api_key_env": "CODPROBE_API_KEY",
     "repository": "https://example.invalid/my-model",
     "license": "apache-2.0",
     "quantization": "Q4_K_M"
   }
   ```

   API keys are read only from the environment variable named by
   `api_key_env` (`CODPROBE_API_KEY` by default), never from `model.json`.

3. Validate the workspace:

   ```sh
   codeprobe validate
   codeprobe tasks list
   codeprobe models list
   ```

4. Run the benchmark:

   ```sh
   codeprobe run --model my-model
   ```

   On a macOS host without Docker, explicitly opt in to the compatibility
   backend:

   ```sh
   codeprobe run --model my-model --backend sandbox-exec
   ```

5. Inspect the result:

   ```sh
   codeprobe results latest my-model
   codeprobe results validate "$(codeprobe results latest my-model)"
   codeprobe results compare --model my-model
   ```

## CLI

| Command | Purpose |
|---|---|
| `codeprobe run --model <name> [flags]` | Run the benchmark for one registered model. |
| `codeprobe examine --model <name>` | Alias for `run`. |
| `codeprobe validate` | Validate workspace layout, task catalog, and model registry. |
| `codeprobe enhance` | Alias for `validate`; prints the task table. |
| `codeprobe tasks list` | List tasks in difficulty order. |
| `codeprobe tasks validate <file>...` | Parse and validate task definition files. |
| `codeprobe models list` | List registered model directories. |
| `codeprobe results list <model>` | List timestamped run directories. |
| `codeprobe results latest <model>` | Print the newest run directory. |
| `codeprobe results validate <path>...` | Validate run directories or a model results directory. |
| `codeprobe results compare <path>...` | Render a Markdown comparison table. |
| `codeprobe results leaderboard [--stack <id>] [--json]` | Render a cross-model leaderboard with repeated-run statistics. |
| `codeprobe version` | Print build identity. |
| `codeprobe --role <enhancer\|examiner>` | Legacy role entrypoint; prints the validated workspace. |

Important `run` flags:

| Flag | Default | Meaning |
|---|---|---|
| `--model` | required | Directory name under `models/`. |
| `--tasks` | all | Comma-separated task IDs. |
| `--attempts` | `1` | Generation attempts per task. The first attempt is authoritative; pass@K uses any successful attempt. |
| `--seed` | `42` | Sampling seed recorded in the run. |
| `--max-tokens` | `16384` | Maximum completion tokens per request. |
| `--temperature` | `0.2` | Sampling temperature. |
| `--top-p` | `0.95` | Nucleus sampling probability. |
| `--top-k` | server default | top-k sampling. |
| `--backend` | `auto` | `auto` selects Docker; `sandbox-exec` is explicit macOS compatibility. |
| `--docker-image` | stack default | Build/run image (overrides the selected stack default). |
| `--stack` | auto | Stack selector, for example `python` or `csharp-dotnet@net10.0`. |
| `--project` | unset | Project directory used for stack inference. |
| `--target-framework` | `net10.0` | Shorthand for `--stack csharp-dotnet@<tfm>`. |
| `--streaming` | on | Disabled with `--no-stream`; TTFT is then recorded as unavailable. |
| `--no-warmup` | off | Skip the untimed warm-up request. |
| `--base-url` | model registry | Override the testee inference endpoint. |
| `--examiner-base-url` | unset | Inference endpoint used by the examining agent, if known. Metadata is probed independently; when it matches the testee endpoint, shared use is recorded explicitly. `CODPROBE_EXAMINER_API_KEY` is used as its bearer token when set. |

Stack selection default: explicit `--stack` / `--target-framework` > evidence
from `--project` > C# on .NET 10. Tasks that are not available for the selected
stack are skipped and recorded as skipped. Scores from different stacks are
never compared.

See `codeprobe run -h` for every flag.

## Tasks

Tasks are Markdown files under `tasks/`. Each has YAML-like front matter and
`## Prompt`, `## Requirements`, `## Acceptance Criteria`, and `## Execution`
sections. The execution section contains exactly one fenced JSON block with the
build command, one or more run specifications, deterministic checks, and a
source policy.

The catalog is ordered from simple to complex. Task IDs must match filenames,
and difficulty must not decrease as IDs increase. All eight bundled tasks use
only the .NET base class library.

See [docs/task-format.md](docs/task-format.md) for the full format, check types,
and a complete example.

## Isolation and execution

Generated code is untrusted.

- **Docker backend** (default): no network, read-only root filesystem, all
  capabilities dropped, `no-new-privileges`, non-root user, CPU/memory/PID
  limits, a bounded timeout, and output caps. Commands run in a container, not
  directly on the host.
- **sandbox-exec backend** (macOS, explicit): runs commands directly on the
  host under a deprecated Seatbelt profile that denies network and writes
  outside the workspace, permits global file-metadata reads and broad process
  and Mach operations, applies per-process CPU-time and per-file size `ulimit`
  caps, and cannot enforce memory, CPU-core or PID limits. It is a
  compatibility fallback for hosts without Docker, not a strong sandbox for
  hostile code.
- Builds and programs run in a disposable execution tree, so the submitted
  `code/` directory remains exactly as received.
- Source extraction rejects absolute paths, traversal, duplicates, reserved
  directories, oversized submissions, and package references when the task
  forbids them.

See [docs/execution.md](docs/execution.md) for the backend contracts.

## Results and scoring

Every run creates a new directory and never overwrites an existing one:

```text
results/<model_name>/<YYYY-MM-DD_HH-MM-SSZ>/
├── run.json
├── summary.md
├── metadata-score.json
├── testee/{environment,model,server}.json
├── examiner/{environment,model,server,stats}.json
├── tasks/<task-id>/
│   ├── prompt.md, response.md, code/, build.log, test.log
│   └── timing.json, score.json, notes.md
└── raw/{commands,server,model}/
```

A task score is the sum of:

- **Acceptance** (70): passed deterministic checks.
- **Build and contract** (10): build, exit codes, exact output, source policy.
- **Code quality** (10): compiler warnings, dead code, formatting, edge cases.
- **Efficiency** (10): runtime relative to the task limit.

Failed tasks are capped at 69. The test score is the difficulty-weighted mean
of task scores. Metadata completeness and run quality are scored separately on
a 0–100 scale. Confidence is high only when both diagnostics are at least 90.

See [docs/results.md](docs/results.md) for the schemas, scoring formulas, and
comparison rules, and [docs/models.md](docs/models.md) for model registration.

## Metadata rules

Metadata collection starts before the first testee prompt. Unknown values are
stored as `null` with a reason and the command or endpoint that was attempted.
Measured values, server-reported values, and values inferred from model files
are kept distinct. Raw command output and server responses are saved under
`raw/`, with credentials redacted.

Supported model-file probes include GGUF and safetensors metadata, SHA-256
hashing, file sizes and total blob size. The inference server is probed through
`/v1/models`, `/health`, `/version`, `/props`, and `/metrics` when available.

Examiner self-metadata is collected separately from testee metadata.
`examiner/server.json` is never copied from `testee/server.json`: when
`--examiner-base-url` is not configured, its fields are `null` with reasons and
evidence in `raw/server/examiner/`; when a configured examiner endpoint matches
the testee endpoint, both server records explicitly mark the server as shared
because concurrent examiner and testee load may interfere with timing.

## Development

```sh
gofmt -l .                 # must print nothing
go test ./...
go vet ./...
scripts/test.sh            # gofmt check, tests, vet
CODPROBE_E2E_TEST=1 go test ./internal/examiner -run TestEndToEndRun -v
```

The end-to-end test starts a fake OpenAI-compatible server, builds a real
submitted project through the macOS sandbox backend, validates the resulting
run artifact, and is skipped unless `CODPROBE_E2E_TEST=1` is set.

Repository layout:

```text
cmd/codeprobe        CLI entrypoint
internal/cli         command parsing and dispatch
internal/app         legacy role entrypoint
internal/validator   workspace/task/model validation
internal/examiner    run orchestration, scoring, reports
internal/execution   execution backends and source extraction
internal/inference   OpenAI-compatible client
internal/measurement latency, token, and throughput aggregation
internal/metadata    environment/model/server collection and scoring
internal/model       model registry
internal/results     run directories, schema, validation, comparison
internal/scoring     task, aggregate, and run-quality scoring
internal/task        task schema, parser, catalog, checks
tasks/               benchmark task catalog
models/              registered testee models
results/             generated runs (never edited by hand)
docs/                format and schema documentation
scripts/             build, test and release helpers
```

## Status and limitations

- Docker execution is implemented but could not be exercised on the macOS
  development host used for this repository; the macOS sandbox backend and a
  full build/run cycle are covered by tests.
- The benchmark's task catalog targets small console programs. It is a
  reproducible coding benchmark, not a general software-engineering
  evaluation.
- Token accounting depends on the inference server. When usage is absent,
  CodeProbe records a labelled byte-based estimate instead.
- Concurrent use of a shared inference server cannot be observed through the
  OpenAI-compatible API and is recorded as unknown.

## License

See [LICENSE](LICENSE).
