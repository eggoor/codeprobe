# Models

Each subdirectory is a registered testee model. The directory name must match
`results/<model_name>/` exactly.

- Add connection and provenance data in `<name>/model.json`.
- Or configure one shared endpoint in `url.txt`.
- API keys are read from `CODPROBE_API_KEY` by default (`api_key_env`).

Quick setup:

```sh
mkdir -p models/my-model
echo 'http://127.0.0.1:8080/v1' > models/url.txt
codeprobe models list
codeprobe run --model my-model
```

See [../docs/models.md](../docs/models.md) for the full `model.json` schema and
metadata collection rules.
