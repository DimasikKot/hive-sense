#!/bin/sh
set -eu
cd "$(dirname "$0")/.."

wait_http() {
    url=$1
    label=$2
    i=0
    while [ "$i" -lt 60 ]; do
        if curl -fsSL --max-time 3 "$url" >/dev/null 2>&1; then
            echo "$label ok: $url"
            return 0
        fi
        i=$((i + 1))
        sleep 2
    done
    echo "$label is not ready: $url" >&2
    docker compose logs --tail=50 backend gateway analytics >&2 || true
    return 1
}

for service in postgres redis-backend redis-gateway redis-analytics kafka backend gateway analytics; do
    if ! docker compose ps --status running --services | grep -qx "$service"; then
        echo "service is not running: $service" >&2
        docker compose ps >&2
        exit 1
    fi
done

wait_http "http://localhost:8081/healthz" "gateway"
wait_http "http://localhost:8080/docs/" "backend swagger"
echo "smoke check passed"
