# Model registration

Every subdirectory of `models/` is a registered testee model. The directory
name is the model name and must also be the name used under `results/`.

```text
models/
├── url.txt                 # optional shared inference endpoint
├── my-model/
│   ├── model.json          # optional connection and provenance data
│   └── ...                 # optional model blobs; never copied into results
└── another-model/
    └── model.json
```

The registry ignores non-directory entries and dot-directories. A model
directory may be empty when `models/url.txt` supplies the endpoint.

## Endpoint resolution

1. `--base-url` on the command line.
2. `base_url` in `models/<name>/model.json`.
3. The first non-empty, non-comment line of `models/url.txt`.
4. Otherwise the run fails during preflight with a descriptive error.

The base URL must be an absolute HTTP or HTTPS URL without embedded
credentials. OpenAI-compatible endpoints usually end in `/v1`:

```text
http://127.0.0.1:8080/v1
```

CodeProbe derives chat/model endpoints from the base URL and probes
`/health`, `/version`, `/props`, and `/metrics` at the server root.

## `model.json`

The file is optional. The decoder rejects unknown fields, so typos fail loudly
instead of being ignored.

```json
{
  "name": "my-model",
  "provider": "openai-compatible",
  "model_id": "my-model-2026-12",
  "base_url": "http://127.0.0.1:8080/v1",
  "api_key_env": "CODPROBE_API_KEY",
  "path": "models/my-model",
  "description": "Quantized local model",
  "license": "apache-2.0",
  "repository": "https://example.invalid/my-model",
  "revision": "main",
  "quantization": "Q4_K_M",
  "stream_usage": true,
  "sampling": {
    "temperature": 0.2,
    "top_p": 0.95,
    "top_k": 40,
    "max_tokens": 16384,
    "seed": 42,
    "stop": ["</s>"]
  }
}
```

| Field | Required | Meaning |
|---|---|---|
| `name` | no | Must match the directory name when present. |
| `provider` | no | Only `openai-compatible` is supported. Defaults to it. |
| `model_id` | no | API model identifier sent in requests. Defaults to the directory name. |
| `base_url` | no | Per-model inference endpoint. |
| `api_key_env` | no | Environment variable holding the API key. Defaults to `CODPROBE_API_KEY`. |
| `path` | no | Path of the model files as seen by the inference server. |
| `license`, `repository`, `revision`, `quantization` | no | Provenance metadata copied into `testee/model.json`. |
| `stream_usage` | no | Request `stream_options.include_usage`. Defaults to `true`; set `false` for servers that reject it. |
| `sampling` | no | Model-level sampling defaults, recorded as metadata. |

The fixed evaluation profile in `run.json.settings` is the authoritative
sampling configuration for a run. Model-level sampling values are recorded as
model defaults and are not silently mixed into per-task requests.

## API keys

Secrets are read only from the environment variable named by `api_key_env`.
They are never stored in `model.json`. Raw evidence and `run.json` redact
authorization headers, API-key query parameters, and `sk-...` tokens.

```sh
export CODPROBE_API_KEY='...'
```

## Model blobs

Model files may live in the model directory, but CodeProbe never copies blobs
into `results/`. During metadata collection it records:

- every file path and byte size,
- SHA-256 per file and a manifest hash over the complete set,
- GGUF or safetensors headers when the format is recognized,
- the endpoint's `/v1/models` and `/props` answers, including a model path that
  may differ from the examiner host.

Unknown values are stored as `null` with a reason in `testee/model.json`.

## Listing models

```sh
codeprobe models list
codeprobe models list --json
```

The result directory contract requires `results/<model_name>/` to match a
`models/<model_name>/` directory. A run for an unregistered model is rejected;
CodeProbe never creates a results directory for a model that does not exist.
