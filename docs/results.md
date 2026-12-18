# Results and scoring

A run creates exactly one timestamped directory under `results/<model_name>/`.
Existing runs are never overwritten. The timestamp is the UTC start of metadata
collection in modified ISO 8601 form (`YYYY-MM-DD_HH-MM-SSZ`); collisions gain
fractional seconds (`YYYY-MM-DD_HH-MM-SS.ffffffZ`).

```text
results/<model_name>/<timestamp>/
├── run.json                  # index, settings, aggregates, scores, artifacts
├── summary.md                # human-readable report
├── metadata-score.json       # metadata completeness detail
├── testee/
│   ├── environment.json
│   ├── model.json
│   └── server.json
├── examiner/
│   ├── environment.json
│   ├── model.json
│   ├── server.json
│   └── stats.json
├── tasks/<task-id>/
│   ├── prompt.md
│   ├── response.md
│   ├── code/                 # submitted project, exactly as received
│   ├── build.log
│   ├── test.log
│   ├── timing.json
│   ├── score.json
│   └── notes.md
└── raw/
    ├── commands/             # host and toolchain probes
    ├── server/               # /models, /health, /props, /metrics evidence
    └── model/                # file listings, hashes, headers
```

Secondary attempts live under `tasks/<task-id>/attempts/<n>/`. The first
attempt is authoritative for the task score; pass@K succeeds when any attempt
passes.

## Order of operations

1. Create the run directory.
2. Validate the model registry, task catalog, and selected tasks.
3. Collect testee environment, model, and server metadata; write raw evidence.
4. Collect examiner environment/model metadata and independently probe the
   examiner inference server when configured (`--examiner-base-url`). Without a
   configured examiner endpoint, `examiner/server.json` keeps values `null`
   with reasons and status evidence; it never copies `testee/server.json`.
   Identical configured testee and examiner endpoints are recorded as shared.
5. Score metadata and write `metadata-score.json` and the initial `run.json`.
6. Preflight the execution backend and inference provider.
7. Run the untimed warm-up request (unless disabled).
8. Run tasks in catalog order, writing artifacts after every task.
9. Aggregate measurements, compute scores and run quality, write `run.json`,
   `summary.md`, and final `examiner/stats.json`.

No testee prompt is sent before step 3 completes.

## `run.json`

The top-level document contains:

- `schema_version`, `status` (`running`, `completed`, `failed`), and `error`.
- `model_name` and `model_dir`; the name must match both `models/` and
  `results/`.
- start/end timestamps and wall-time breakdown: `total_wall_s`,
  `metadata_collection_s`, `benchmark_wall_s`, `scoring_wall_s`.
- `settings`: attempts, seed, streaming, max tokens, temperature, top-p, top-k,
  target framework, provider, model ID, redacted base URL, backend details,
  evaluation profile, warm-up flag, and system-prompt hash.
- `tokens`, `timing`, `throughput`, `reliability`, `resources`, and `derived`
  aggregates.
- `warmup`: the untimed request and its measurements.
- `scores`: overall, test, metadata completeness, run quality, confidence,
  provisional flag, pass@1/pass@K, per-difficulty breakouts, run-quality detail,
  and tie-break inputs.
- `artifacts`: relative paths to every standard artifact.

Unknown resource values are `null`. They are never replaced with guesses.

## Task scoring

Each task has four components:

| Component | Points | Rule |
|---|---:|---|
| Acceptance | 70 | `70 * passed_checks / total_checks`. `passed` requires every check. |
| Build and contract | 10 | Build success (4), exit codes (2), normalized stdout/stderr (2), source policy and no forbidden dependencies (2). |
| Code quality | 10 | Start at 10; subtract for compiler warnings, dead code, formatting, and unhandled edge cases. |
| Efficiency | 10 | Runtime relative to the task limit: ≤25% = 10, ≤50% = 7, ≤75% = 4, ≤100% = 1, >100% = 0. |

If there is no accepted submission (no source files and the build did not succeed), every component, every contract sub-score, and the task score are 0. If source files were submitted but the build did not succeed (including a build timeout), quality is 0 and the contract earns only the 2 source-policy points when no policy was violated.

`task_score = acceptance + contract + quality + efficiency`, clamped to 0–100.
A failed task is capped at 69. If a task declares a hard time limit, exceeding
it fails the contract component and the task cannot pass.

The test score is the difficulty-weighted mean over all selected tasks:

```text
test_score = sum(weight_i * task_score_i) / sum(weight_i)
```

Unattempted tasks count as zero. The overall score equals the test score.
Metadata completeness and run quality are diagnostics and are not added.

## Metadata completeness

`metadata-score.json` scores collection quality, not model quality:

| Area | Points |
|---|---:|
| Environment | 30 |
| Model | 40 |
| Server | 30 |

Each item is `present`, `unavailable`, or `missing`. Full credit requires saved
evidence. A documented unavailable value earns half credit; an unattempted or
missing value earns zero. An explicit absence (for example no GPU, or zero swap)
counts as present when backed by evidence.

## Run quality

Run quality scores trustworthiness:

| Area | Points |
|---|---:|
| Timing and token completeness | 30 |
| Environment control | 20 |
| Reproducibility | 20 |
| Reliability | 15 |
| Artifact completeness | 15 |

The same full/half/zero rule applies. Examiner self-information is part of
artifact completeness.

## Confidence and provisional results

- `confidence = high` when metadata completeness and run quality are both ≥ 90.
- `confidence = medium` when both are ≥ 70.
- Otherwise `confidence = low`.
- `provisional = true` when either diagnostic is below 70.

A provisional score is still saved, but `summary.md` labels it clearly. Equal
overall scores are tie-broken by the difficulty-weighted hard-task score, then
metadata completeness, then lower benchmark wall time.

## Timing and throughput

Durations are seconds unless the field ends in `_ms`; sizes are bytes; rates are
tokens per second.

- `ttft_ms`: time from request send to the first streamed text token. It is
  always client-measured.
- `prefill_ms`: server-reported prompt processing when the server provides it
  (`timings.prompt_ms` / prompt eval), otherwise TTFT marked as an estimate.
  `prefill_estimated` is `false` when server timings are used.
- `decode_ms`: server-reported generation time when the server provides it
  (`timings.predicted_ms`), otherwise first token to last token.
- `prompt_tokens_per_s`: aggregate uncached prompt tokens divided by aggregate
  prefill seconds. Only requests with a positive prefill time and
  uncached prompt tokens (`prompt_tokens - cached_prompt_tokens`, never below 0)
  contribute to the numerator and denominator; fully cached prompts are excluded
  from prompt-rate totals and per-request prompt-rate distributions.
- `generation_tokens_per_s`: aggregate completion tokens divided by aggregate
  decode seconds. Only requests with a positive decode time contribute to the
  numerator and denominator.
- `end_to_end_tokens_per_s`: total tokens divided by benchmark wall time.
- `throughput.method`: `server` when every successful request with timing had
  server timings, `client_estimate` when none had, `mixed` when both appear, or
  `unavailable` when no successful request reported prefill or decode timing.
- Per-request distributions include count, mean, median, p95, min, max, and
  population standard deviation.

Rates are computed from totals over total seconds, never by averaging
per-request rates. Token totals remain the raw prompt/completion counts; cached
prompt tokens are excluded only from prompt-rate calculations because they are
not processed again. Token counts are server-reported when available; otherwise
CodeProbe labels an estimate. Sources are never mixed silently.

## Resources

`run.json.resources` records host resource samples taken during the benchmark.
When the inference endpoint is local (`localhost`, a loopback IP, or an IP of a
local interface), CodeProbe samples host CPU/RAM and NVIDIA GPU metrics and
stores peak/average values. Values are system-wide and include builds and the
examiner. When the inference endpoint is remote, resource values are `null` and
`notes` explain that the inference server's resource use was not measured.

## Examiner stats

`examiner/stats.json` describes the examining harness/agent, not the testee.
Wall-clock times, requests sent to the testee, and file/error/retry counts may
be recorded when the harness can observe them. Examiner token, TTFT, and
throughput fields remain `null` with a reason because the harness does not
expose the examining agent's usage.

## Inspecting results

```sh
codeprobe results list my-model
codeprobe results latest my-model
codeprobe results validate results/my-model
codeprobe results compare --model my-model
codeprobe results compare results/my-model/2026-12-16_12-00-00Z \
                          results/my-model/2026-12-17_09-30-00Z
```

`results validate` checks the model-name/path match, timestamp format, JSON
validity, UTF-8, required artifacts, score ranges, and per-task consistency.
`results compare` renders a Markdown table ordered by run start time.

## Leaderboard

```sh
codeprobe results leaderboard
codeprobe results leaderboard --stack python-cpython --json
```

`results leaderboard` scans every readable `run.json` under the results root and
renders a Markdown ranking across models. Only completed runs with scores are
included; excluded runs are counted by reason (`failed`, `running`,
`missing_scores`). Unreadable model directories or corrupt runs are reported as
warnings on stderr without aborting.

Runs are grouped into cohorts by stack ID and task-set hash, because scores are
only comparable within the same stack and task set. A missing stack is shown as
`unknown`, and a missing task-set hash is shown as `unrecorded`. Each cohort
shows one row per model with its run count, mean overall score with sample
standard deviation, min/max, mean pass@1, hard-task score, metadata
completeness, run quality, benchmark wall time, lowest confidence, latest run,
and—when measured—mean generation tokens/s and TTFT milliseconds. A `*` marks a
model with any provisional run.

Rows are ordered by mean overall score, then mean hard-task score, mean metadata
completeness, lower mean benchmark wall time, and model name; overall ties are
compared after rounding to two decimals. Generation tokens/s and TTFT are
informational only: they depend on hardware and server configuration and never
affect the rank. `--stack` restricts output to one stack ID, and `--json` emits
the leaderboard structure.

## Failure runs

A run that fails before a model score is assigned still keeps its preflight
metadata and evidence. `run.json` records `status: failed` and the error,
`summary.md` explains the failure, and no model score is written. Do not treat
a failed run as a zero-score model result.
