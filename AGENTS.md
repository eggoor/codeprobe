Our goal is to inspect abilities of different LLMs in modern software development and collect statistics.

Agent manualy started by user in the repo root become either an **Enhacer** (who improves/fixes testing framework) or an **Examiner** who examines (test) given target (testee) model. 

There is a ./models dir, each subdir there defines a testee model.

There is also ./tasks dir containing definitions of the task which target model should implement, each task in its own separate .md file.

The tasks should be sorted from simple to complex, the very first (most simple) task is to write the minimal possible app which does nothing and just exits with code 0, the secont task is the "Hellow world" app, third one is the app which takes command line argument and outputs it to stdout, next one takes two integer arguments and prints their sum, diff(subtraction), multiplication and division, then task involving loops and so on, the only requirement is that each next task is more complex than previous.

## Examiner contract: collect metadata before testing

The first Examiner's action is not to send a prompt to the testee. The first action is to create the run directory and capture the pre-test snapshot described below. **Collect first, generate second.**

Never invent a value. If a value cannot be measured, is hidden by the inference server, or is not applicable, store `null`, a short `reason`, and the command/endpoint that was tried. Distinguish measured values from server-reported values and from values inferred from a model file. Record units for every number.

## Stack under test

Unless otherwise explicitly specified by the user, the Examiner shall instruct the model under to write code using the latest stable version of the C# programming language supported on the latest stable LTS version of .NET.

### Results directory contract

```
results/<model_name>/<YYYY-MM-DDTHH:MM:SSZ>/
├── run.json                  # index, settings, aggregates, scores, artifact list
├── summary.md                # human-readable report
├── metadata-score.json       # per-field metadata completeness detail
├── testee/
│   ├── environment.json      # host that runs inference
│   ├── model.json            # exact testee model
│   └── server.json           # inference server
├── examiner/
│   ├── environment.json      # examiner's host
│   ├── model.json            # examiner's model/agent
│   ├── server.json           # examiner's inference server
│   └── stats.json            # examiner's own operational statistics
├── tasks/
│   └── <task-stem>/          # e.g. task-001-minimal-noop
│       ├── prompt.md
│       ├── response.md
│       ├── code/             # submitted project, exactly as received
│       ├── build.log
│       ├── test.log
│       ├── timing.json
│       ├── score.json
│       └── notes.md
└── raw/
    ├── commands/             # raw output of lscpu, free, nvidia-smi, dotnet --info, etc.
    ├── server/               # /props, /metrics, /health, logs, process info
    └── model/                # file listings, hashes, headers, gguf/safetensors metadata
```

Rules:

- `results/<model_name>/` must have exactly the same name as the corresponding `models/<model_name>/` directory. If no such model directory exists, stop and ask; do not create results for an unknown model.
- `results/<model_name>/` may contain only timestamp subdirectories, never loose run files.
- The timestamp is the UTC start time of the test in ISO 8601 format: `YYYY-MM-DDTHH:MM:SSZ`, for example `2026-12-15T12:34:56Z`. The test starts when metadata collection starts, not when the first model request is sent. Store the same value in `run.json.started_at_utc`.
- If two runs would start in the same second, add fractional seconds (`YYYY-MM-DDTHH:MM:SS.ffffffZ`); if a collision is still possible, wait until the next second. Never overwrite or reuse an existing run directory.
- On a filesystem that rejects `:` in names, replace each `:` with `-` in the directory name and store the canonical ISO 8601 value in `run.json`. This repository is on POSIX, so prefer the real ISO 8601 name.
- All files are UTF-8. JSON must parse, must not contain `NaN`/`Infinity`, and must use `null` for unknown values.

### 1. Testee runtime environment (`testee/environment.json`)

This describes the host that actually executes the model, which may be remote from the examiner. Collect as much as the host/API exposes; save raw command output under `raw/commands/`. If generated code is built or executed on a different host than inference, record both hosts and label every value with the host it belongs to (use `examiner/environment.json` for the harness host when it is the examiner's host).

- **Host**: hostname, stable machine-ID hash, hardware vendor/model, virtualization (`bare-metal`, `vm`, `container`), cloud instance type, cgroup CPU/memory limits.
- **Operating system**: distribution, version, kernel, architecture, libc version, timezone (must be UTC for timestamps), boot time and uptime.
- **CPU**: model, vendor, socket count, physical cores, logical threads, base/boost/current frequency, L1/L2/L3 cache sizes, NUMA nodes, ISA features (`avx2`, `avx512f`, `amx`, etc.), frequency governor.
- **Memory**: total RAM, available RAM, swap total/free, memory type/speed if exposed.
- **GPU/NPU/accelerator**: for each device: index, vendor, model, count, VRAM total/free, driver version, CUDA/ROCm/Metal/Vulkan/SYCL version, compute capability, current and maximum clocks, power limit, temperature, ECC/MIG state, PCIe generation/width, utilization.
- **Storage**: path of the model files, backing device, filesystem, free space, read throughput if practical, whether storage is local or networked.
- **.NET runtime**: `dotnet --info`, all SDKs and runtimes, `global.json`, selected C# language version, relevant OS packages.
- **Load and thermal state**: load average, CPU/GPU utilization, throttling flags, power profile, significant competing processes, fan/power/ambient notes.
- **Network**: inference endpoint, local or remote, RTT, bandwidth, proxy/TLS details.
- **Measurement conditions**: quiet machine or not, display/session state, power source, other benchmarks running, and anything else that could affect timing.

### 2. Testee model (`testee/model.json`)

Record both what the model directory says and what the inference server reports; note disagreements.

- **Identity**: provider, API model ID, display name, version/revision, model family, repository URL, license, quantization tag. If the API alias differs from the model directory name, record both and explain the mapping.
- **Blob and files**: exact path(s) as seen by the inference server (which may differ from `models/<model_name>/` on the examiner host), every shard filename, bytes per file, total blob size, SHA-256 per file, and a manifest/hash of the complete set. Do not copy model blobs into `results/`.
- **Format and quantization**: GGUF, MLX, safetensors, PyTorch, or other; quantization type (for example `Q4_K_M`, `IQ1_M`, `4bit`), bits per weight, group size, mixed-precision details, tensor dtype, KV-cache dtype.
- **Size and parameters**: total parameter count, active parameter count for MoE models, `weights_bytes`, `biases_bytes`, other tensor bytes, embedding/output tensor sizes. Many LLM checkpoints fuse biases into weight tensors or do not report them separately: in that case set `biases_bytes` to `null` and explain in `biases_note`; do not guess.
- **Architecture**: layer count, hidden size, attention heads, KV heads, GQA/MQA, FFN/intermediate size, activation, RoPE/context scaling, sliding window, MoE expert count and top-k, vocabulary size, tokenizer, chat template, special tokens, native context window, effective context window, maximum output tokens.
- **Memory footprint**: model load RAM/VRAM, weights footprint, KV-cache size at native context, runtime overhead, peak RAM/VRAM during the test.
- **Sampling and inference settings**: actual temperature, top-p, top-k, min-p, typical-p, repeat/presence/frequency penalties, seed, stop sequences, max tokens, reasoning/thinking mode, response format, logit bias. Record server defaults separately from per-request overrides.
- **Capabilities**: streaming, tool/function calling, JSON mode, vision/audio, embeddings, speculative decoding.
- **Provenance**: download URL, local file timestamps, and metadata obtained from `/models`, `/props`, `gguf-dump`, `safetensors` headers, or equivalent.

### 3. Testee inference server (`testee/server.json`)

- **Software**: product/name, version, build or commit, container image digest, package version.
- **Launch and configuration**: full command line, all flags, environment variables with secrets redacted, config-file path and hash, working directory, PID, start time, uptime.
- **API**: base URL, API dialect/version, model alias, endpoints used, auth scheme (redacted), request timeout, streaming support.
- **Backend and hardware**: CPU/CUDA/ROCm/Metal/Vulkan/SYCL, device list, tensor/pipeline parallelism, GPU split/offload layers, compute dtype, flash attention, paged attention, KV-cache dtype/size.
- **Scheduler and batching**: maximum concurrent requests, continuous batching, batch size, queue depth, prefill/decode limits, prefix caching, speculative decoding/draft model.
- **Observability**: `/health`, `/version`, `/props`, `/metrics`, server logs, GPU metrics, process statistics; save raw responses under `raw/server/`.
- **Accounting**: how prompt/completion/reasoning/cached tokens are counted, whether prompt-processing and generation timings are server-reported, and their units.
- **Shared use**: other clients or requests during the test. If the server is shared, record it; it lowers the run-quality score.

### 4. Examiner self-information (`examiner/`)

The examiner must save the same environment, model, and server information about itself, plus its own operational statistics. This is required even when the examiner and testee share a host or inference server.

- `examiner/environment.json`: same fields as `testee/environment.json`.
- `examiner/model.json`: agent/provider, model ID, version, context window, sampling settings, system-prompt hash (not necessarily the prompt text), capabilities.
- `examiner/server.json`: same fields as `testee/server.json`.
- `examiner/stats.json`: agent harness and version, session ID, start/end UTC, total wall time, turns, tool calls, shell commands, files written, retries, errors, prompt/completion/reasoning/cached tokens, TTFT, prompt and generation tokens/s, cost if known, and any other measurable examiner activity.
- If the examiner cannot observe a value, store `null` with a reason. If examiner and testee share a host/server, state it explicitly and note possible interference.

### 5. Test-run statistics

Write per-request values to `tasks/<task-stem>/timing.json` and aggregates to `run.json`. Use seconds for durations unless the field name ends in `_ms`; use bytes for sizes and tokens/s for rates.

| Metric | Definition |
|---|---|
| `started_at_utc`, `ended_at_utc` | ISO 8601 UTC timestamps for the whole run. |
| `total_wall_s` | From run-directory creation to the final artifact write. |
| `metadata_collection_s` | Time spent collecting environment/model/server/examiner metadata. |
| `benchmark_wall_s` | Time spent sending model requests and executing tests, excluding metadata/scoring. |
| `scoring_wall_s` | Time spent building, running, and scoring submitted code. |
| `task_wall_s` | Per-task wall time. |
| `request_wall_ms` | Per-request wall time from send to final byte. |
| `queue_wait_ms` | Server-side queue wait, if reported. |
| `ttft_ms` | Time to first streamed token, from request send. |
| `prefill_ms` | Prompt-processing time. Prefer server-reported timing; otherwise estimate from TTFT and mark `estimated`. |
| `decode_ms` | First-token-to-last-token generation time. |
| `prompt_reading_s` | Aggregate prompt-processing time across all requests. |
| `generation_s` | Aggregate generation time across all requests. |
| `inter_token_latency_ms` | Gaps between consecutive streamed tokens; report mean/median/p95. |
| `prompt_tokens` | Prompt tokens as counted by the server; if unavailable, local tokenizer with method recorded. |
| `completion_tokens` | Generated tokens. |
| `reasoning_tokens` | Reasoning/thinking tokens, if separately reported. |
| `cached_prompt_tokens` | Prompt tokens served from cache, if reported. |
| `total_tokens` | Server-reported total, or prompt + completion with method recorded. |
| `prompt_tokens_per_s` | Aggregate prompt tokens divided by aggregate prefill seconds. This is prompt-reading speed. |
| `generation_tokens_per_s` | Aggregate completion tokens divided by aggregate decode seconds. This is generation speed. |
| `end_to_end_tokens_per_s` | Total tokens divided by request wall time. |
| `requests_per_s` | Completed requests divided by benchmark wall time. |
| `requests`, `successes`, `failures`, `timeouts`, `retries` | Reliability counts. |
| `finish_reasons` | Count per finish reason (`stop`, `length`, `content_filter`, etc.). |
| `peak_ram_bytes`, `peak_vram_bytes` | Peak host RAM and GPU VRAM during the test. |
| `avg_cpu_pct`, `avg_gpu_pct` | Average utilization over the benchmark. |
| `peak_power_w`, `energy_j`, `peak_temp_c`, `throttled` | Power/thermal data if available. |
| `network_rx_bytes`, `network_tx_bytes`, `rtt_ms` | Network use for remote servers. |
| `cost_usd` | Optional token/API cost, if applicable. |

Derived metrics to save in `run.json.derived`:

- `tasks_attempted`, `tasks_passed`, `pass_rate`
- `pass_at_1`, `pass_at_k`
- `pass_rate_by_difficulty`
- `average_task_score`, `median_task_score`, `score_stddev`
- `compile_success_rate`, `runtime_success_rate`
- `failure_taxonomy`: counts for `build_error`, `runtime_error`, `wrong_output`, `timeout`, `refusal`, `truncation`, `context_overflow`, `invalid_response`, `other`
- `tokens_per_passed_task`, `wall_time_per_passed_task`, `cost_per_passed_task`
- `reasoning_token_ratio`, `completion_token_ratio`
- `cache_hit_rate`
- `score_variance` when multiple attempts are run
- `throughput_by_concurrency` if concurrency is tested

Per-task records should also include: source file count, source lines/bytes, build time, build warnings/errors, acceptance checks passed/total, exit code, stdout/stderr bytes, peak memory, attempts/retries, per-task token counts, and per-task cost. Save them in `tasks/<task-stem>/timing.json` and `tasks/<task-stem>/score.json`.

Aggregation and measurement rules:

- Compute aggregate throughput by dividing **total tokens by total seconds**, not by averaging per-request rates. Also report the per-request mean, median, min, max, p95, and standard deviation.
- Record whether token counts came from server `usage`, a local tokenizer, or an estimate. Never mix sources silently.
- Prefer server-reported prefill/decode timings and record the client-side wall-clock measurement too. If they disagree materially, note it.
- Enable streaming so TTFT and inter-token latency are measurable. If streaming is unavailable, store `null` for TTFT and record the method used.
- Separate cold start from steady state. Record model-load time and the first request separately; exclude cold start from steady-state averages but keep it in `run.json`.
- Run one untimed warm-up request if the server caches or lazily loads. Record that it happened.
- Use a fixed evaluation profile for every model and record it in `run.json.settings`. Record actual request values; if the server overrides them, record both requested and effective values.
- Do not retry model failures. Infrastructure failures may be retried, but every retry must be counted and explained.
- Measure on an otherwise quiet machine. If that is impossible, record the load and lower `run_quality`.

A compact `run.json` shape (the sampling values are an example; replace them with the actual profile used):

```json
{
  "schema_version": 1,
  "model_name": "qwen3.8-flash-next-coder-iq1_m",
  "model_dir": "models/qwen3.8-flash-next-coder-iq1_m",
  "started_at_utc": "2026-12-15T12:34:56Z",
  "ended_at_utc": "2026-12-15T13:10:00Z",
  "total_wall_s": 2104.0,
  "metadata_collection_s": 120.0,
  "benchmark_wall_s": 1900.0,
  "settings": {
    "attempts": 1,
    "seed": 42,
    "streaming": true,
    "max_tokens": 4096,
    "temperature": 0.2,
    "top_p": 0.95,
    "top_k": 40
  },
  "tokens": {
    "prompt_tokens": 0,
    "completion_tokens": 0,
    "reasoning_tokens": 0,
    "cached_prompt_tokens": 0,
    "total_tokens": 0
  },
  "timing": {
    "prompt_reading_s": 0,
    "generation_s": 0,
    "ttft_ms": {"mean": 0, "median": 0, "p95": 0, "min": 0, "max": 0},
    "inter_token_latency_ms": {"mean": 0, "median": 0, "p95": 0},
    "task_wall_s": {}
  },
  "throughput": {
    "prompt_tokens_per_s": 0,
    "generation_tokens_per_s": 0,
    "end_to_end_tokens_per_s": 0,
    "method": "server_timings"
  },
  "resources": {
    "peak_ram_bytes": null,
    "peak_vram_bytes": null,
    "avg_cpu_pct": null,
    "avg_gpu_pct": null,
    "peak_power_w": null,
    "energy_j": null,
    "peak_temp_c": null,
    "throttled": null
  },
  "reliability": {
    "requests": 0,
    "successes": 0,
    "failures": 0,
    "timeouts": 0,
    "retries": 0,
    "finish_reasons": {}
  },
  "scores": {
    "overall_score": 0,
    "test_score": 0,
    "metadata_completeness": 0,
    "run_quality": 0,
    "confidence": "low",
    "provisional": true,
    "pass_at_1": 0,
    "by_difficulty": {}
  },
  "artifacts": {
    "testee_environment": "testee/environment.json",
    "testee_model": "testee/model.json",
    "testee_server": "testee/server.json",
    "examiner_environment": "examiner/environment.json",
    "examiner_model": "examiner/model.json",
    "examiner_server": "examiner/server.json",
    "examiner_stats": "examiner/stats.json",
    "metadata_score": "metadata-score.json",
    "tasks": "tasks/",
    "raw": "raw/",
    "summary": "summary.md"
  }
}
```

### 6. Scoring rules

All 0–100 scores are clamped to that range and rounded to two decimals; rates such as `pass@1` remain in `0..1`.

#### A. Metadata completeness score (`metadata-score.json`)

This scores the examiner's metadata collection, not the model's coding ability.

| Area | Item | Points |
|---|---|---:|
| Environment | OS, kernel, architecture, libc | 4 |
| | CPU model, cores, clocks, cache, ISA | 6 |
| | RAM and swap | 3 |
| | GPU/NPU, VRAM, driver, backend versions | 8 |
| | Storage and model location | 2 |
| | .NET SDK/runtime/global.json | 3 |
| | Load, governor, thermal/quiet state | 2 |
| | Network, container, virtualization | 2 |
| **Environment subtotal** | | **30** |
| Model | Identity, license, repo, revision | 4 |
| | Files, shard sizes, total blob size, SHA-256 | 8 |
| | Format, quantization, bits per weight | 6 |
| | Parameter count, weights bytes, biases bytes | 6 |
| | Architecture, context, tokenizer, chat template | 6 |
| | Memory footprint (weights + KV cache) | 4 |
| | Sampling defaults and effective overrides | 4 |
| | Capabilities | 2 |
| **Model subtotal** | | **40** |
| Server | Software, version, commit, image digest | 8 |
| | Launch command, flags, config | 5 |
| | API endpoint, dialect, auth (redacted) | 4 |
| | Backend, device, parallelism | 5 |
| | KV cache, batching, features | 4 |
| | Health, logs, metrics, token/timing accounting | 4 |
| **Server subtotal** | | **30** |
| **Total** | | **100** |

For every item: full credit if the value is present and backed by saved evidence; half credit if it is genuinely unavailable but the attempt, command, and reason are documented; zero if it is missing or was not attempted. An explicitly recorded absence (for example `gpu: []` on a CPU-only host, or `swap_total_bytes: 0`) counts as present when backed by evidence. Save per-item status (`present`, `unavailable`, `missing`), points, and evidence path in `metadata-score.json`.

#### B. Run quality score (`run.json.scores.run_quality`)

This scores how trustworthy the measurement is.

| Area | Points |
|---|---:|
| Timing and token completeness | 30 |
| Environment control: quiet machine, power, no throttling | 20 |
| Reproducibility: fixed settings, seed, versions, hashes | 20 |
| Reliability: all tasks attempted, retries/errors documented | 15 |
| Artifact completeness: prompts, responses, logs, raw evidence, examiner self-info | 15 |
| **Total** | **100** |

Use the same full/half/zero rule. Examiner self-information is scored here: missing `examiner/environment.json`, `examiner/model.json`, `examiner/server.json`, or `examiner/stats.json` reduces artifact completeness. Record the breakdown in `run.json.scores.run_quality_detail`.

#### C. Test score: model coding performance

Each task receives a score from four components:

| Component | Points | Rule |
|---|---:|---|
| Acceptance | 70 | `70 * passed_checks / total_checks`. Set `passed=true` only when every acceptance check passes. If no checks are defined, derive them from the task's `## Acceptance Criteria` and document the mapping. |
| Build and contract | 10 | Build succeeds in Release: 4; correct exit codes: 2; stdout/stderr exactly match after normalization: 2; no forbidden dependencies/APIs and all source constraints satisfied: 2. |
| Code quality | 10 | Start at 10; subtract 2 per compiler warning (maximum 6), 2 for dead code, 1 for formatting/readability problems, and 2 per required edge case not handled. Floor at 0. |
| Efficiency | 10 | Based on median wall time versus the task's stated limit: `<=25%` = 10, `<=50%` = 7, `<=75%` = 4, `<=100%` = 1, `>100%` = 0. If a task has no limit, award 10 when it completes under the harness default timeout and document that choice. |

`task_score = acceptance + contract + quality + efficiency`, clamped to `0..100`. If a task states a hard time limit, exceeding it fails the contract component and `passed` must be `false`, even when the acceptance checks passed. If `passed=false`, cap `task_score` at 69 so a failed task always ranks below a fully passed task.

Weight each task by difficulty so that harder tasks matter more:

| Difficulty | Weight |
|---|---:|
| `trivial` | 1 |
| `easy` | 2 |
| `easy-medium` | 3 |
| `medium` | 4 |
| `medium-hard` | 6 |
| `hard` | 8 |
| `expert` | 10 |

`test_score = sum(weight_i * task_score_i) / sum(weight_i)` over all tasks. Unattempted tasks count as zero. A task may be excluded only when the task itself is defective; record the reason and exclude it consistently.

Use the first attempt for the primary score. Define `pass@1 = passed_tasks / total_tasks`; if multiple attempts are run, report `pass@1` and `pass@k` separately and do not silently pick the best attempt.

#### D. Overall score and confidence

- `overall_score = test_score`. This is the model's score for the run.
- Raw `prompt_tokens_per_s` and `generation_tokens_per_s` are hardware- and server-dependent. Report them as measurements; do not compare them across different hardware without normalization. The only speed-related contribution to the model score is the task-level efficiency component.
- `metadata_completeness` and `run_quality` are diagnostics; do not add them to the model score, because that would reward or punish the model for the examiner's data collection.
- `confidence = "high"` when metadata completeness and run quality are both at least 90; `"medium"` when both are at least 70; otherwise `"low"`.
- Set `provisional = true` when metadata completeness is below 70 or run quality is below 70. A provisional score is still saved but must be labeled as such in `summary.md`.
- Tie-break equal overall scores by the difficulty-weighted hard-task score, then by metadata completeness, then by lower benchmark wall time. Record tie-break inputs in `run.json`.

### 7. Procedure

1. Resolve the exact `models/<model_name>/` directory. If it does not exist, stop and ask the user.
2. Create `results/<model_name>/<UTC ISO 8601 timestamp>/` and its subdirectories. Do not overwrite an existing run.
3. Collect testee environment, model, and server metadata; save normalized JSON and raw command output. Probe `models/<model_name>/` and repo-level endpoint/config files such as `models/url.txt` for the endpoint, model ID, configs, launch scripts, or model files. If the model directory is empty, do not skip the model metadata: inspect the inference server (`/models`, `/props`, process command line, referenced model paths), record what is available, and ask the user for values that cannot be discovered.
4. Collect examiner environment, model, and server metadata, then create `examiner/stats.json`; update the stats at the end of the run.
5. Compute `metadata-score.json`.
6. Warm up the inference server if appropriate and record cold-start behavior. If the server is unreachable or fails health checks, stop, save the preflight metadata and the error, and report the failure; do not assign a model score.
7. Run the tasks in order. For each task, save the exact prompt, raw response, submitted code, build log, test log, timing, score, and notes.
8. Compute per-task and aggregate statistics and scores. Write `run.json` and `summary.md`.
9. Validate the run directory and finish with a short report to the user containing the run directory path, score, confidence, pass counts, and any missing metadata.

Useful probes (save their raw output under `raw/`):

```sh
date -u +%Y-%m-%dT%H:%M:%SZ
uname -a
cat /etc/os-release
lscpu
free -b
nvidia-smi --query-gpu=index,name,memory.total,memory.used,driver_version,compute_cap,clocks.current.graphics,power.draw,temperature.gpu --format=csv
rocm-smi
dotnet --info
curl -s "$BASE_URL/models"
curl -s "$BASE_URL/props"
curl -s "$BASE_URL/metrics"
ps -o pid,etime,args -p "$SERVER_PID"
sha256sum <model-files>
stat -c '%n %s' <model-files>
```

On macOS use `system_profiler SPHardwareDataType`, `sysctl -n machdep.cpu.brand_string hw.memsize`, and the equivalent Metal/MLX probes.

### 8. Final validation checklist

- [ ] `results/<model_name>/` exactly matches `models/<model_name>/`.
- [ ] Run directory name is the UTC ISO 8601 test start and was never overwritten.
- [ ] `run.json`, all metadata JSON, and all per-task JSON parse successfully.
- [ ] Testee and examiner environment/model/server files exist; unknown values are `null` with reasons.
- [ ] Model file sizes, total blob size, and SHA-256 hashes are saved.
- [ ] Raw evidence is saved under `raw/`; secrets are redacted.
- [ ] Every attempted task has prompt, response, code, build log, test log, timing, score, and notes.
- [ ] `prompt_tokens_per_s` and `generation_tokens_per_s` are present, with their measurement method.
- [ ] Overall/test/metadata/run-quality scores and confidence are present.
- [ ] `summary.md` states the score, confidence, pass counts, timing/throughput, missing metadata, and caveats.
