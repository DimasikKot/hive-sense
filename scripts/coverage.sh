#!/bin/sh
set -eu
cd "$(dirname "$0")/.."

pkgs=$(go list ./... | while read p; do
    d=${p#hivesense/}
    [ "$d" = "$p" ] && d=.
    if ls "$d"/*_test.go >/dev/null 2>&1; then echo "$p"; fi
done | paste -sd, -)

go test -count=1 -coverpkg="$pkgs" -coverprofile=cover.out ./...
go tool cover -func=cover.out | tail -1
