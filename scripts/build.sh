#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
output=${OUTPUT:-"$root/dist/codeprobe"}
version=${VERSION:-$(git -C "$root" describe --tags --always --dirty 2>/dev/null || printf 'dev')}
commit=${COMMIT:-$(git -C "$root" rev-parse --short HEAD 2>/dev/null || printf 'none')}
built=${DATE:-$(date -u '+%Y-%m-%dT%H:%M:%SZ')}

mkdir -p "$(dirname -- "$output")"

ldflags="-s -w"
ldflags="$ldflags -X github.com/eggoor/codeprobe/internal/version.Version=$version"
ldflags="$ldflags -X github.com/eggoor/codeprobe/internal/version.Commit=$commit"
ldflags="$ldflags -X github.com/eggoor/codeprobe/internal/version.Date=$built"

cd "$root"
CGO_ENABLED=${CGO_ENABLED:-0} go build -trimpath -ldflags "$ldflags" -o "$output" ./cmd/codeprobe
printf 'built %s (%s, %s)\n' "$output" "$version" "$commit"
