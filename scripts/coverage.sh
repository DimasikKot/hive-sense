#!/bin/sh
set -eu
cd "$(dirname "$0")/.."

pkgs=$(go list ./... | while read p; do
    d=${p#hivesense/}
    [ "$d" = "$p" ] && d=.
    if ls "$d"/*_test.go >/dev/null 2>&1; then echo "$p"; fi
done | paste -sd, -)

go test -count=1 -coverpkg="$pkgs" -coverprofile=cover.out ./...
total_line=$(go tool cover -func=cover.out | awk '$1 == "total:" {print; exit}')
echo "$total_line"
coverage=$(printf '%s\n' "$total_line" | awk '{gsub(/%/, "", $3); print $3}')
awk -v coverage="$coverage" 'BEGIN { exit (coverage + 0 < 50) }'
