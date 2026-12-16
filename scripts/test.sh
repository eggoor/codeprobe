#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"

unformatted=$(gofmt -l .)
if [ -n "$unformatted" ]; then
	printf 'gofmt required for:\n%s\n' "$unformatted" >&2
	exit 1
fi

go vet ./...
go test ./...

printf 'all checks passed\n'
