#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
dist="$root/dist"
version=${VERSION:-$(git -C "$root" describe --tags --always --dirty 2>/dev/null || printf 'dev')}
commit=${COMMIT:-$(git -C "$root" rev-parse --short HEAD 2>/dev/null || printf 'none')}
built=${DATE:-$(date -u '+%Y-%m-%dT%H:%M:%SZ')}

mkdir -p "$dist"

for target in \
	linux/amd64 linux/arm64 \
	darwin/amd64 darwin/arm64 \
	windows/amd64 windows/arm64
do
	goos=${target%/*}
	goarch=${target#*/}
	name="codeprobe_${version}_${goos}_${goarch}"
	binary="$name"
	if [ "$goos" = "windows" ]; then
		binary="$name.exe"
	fi

	ldflags="-s -w"
	ldflags="$ldflags -X github.com/eggoor/codeprobe/internal/version.Version=$version"
	ldflags="$ldflags -X github.com/eggoor/codeprobe/internal/version.Commit=$commit"
	ldflags="$ldflags -X github.com/eggoor/codeprobe/internal/version.Date=$built"

	(
		cd "$root"
		CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
			go build -trimpath -ldflags "$ldflags" -o "$dist/$binary" ./cmd/codeprobe
	)

	if [ "$goos" = "windows" ]; then
		(cd "$dist" && zip -q "$name.zip" "$binary")
		rm -f "$dist/$binary"
	else
		(cd "$dist" && tar -czf "$name.tar.gz" "$binary")
		rm -f "$dist/$binary"
	fi
	printf 'packaged %s\n' "$name"
done
