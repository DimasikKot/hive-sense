#!/bin/sh
set -eu
cd "$(dirname "$0")/.."

wait_http() {
    url=$1
    label=$2
    i=0
    last_code=000
    echo "[smoke] waiting for $label: $url (timeout 120s)"
    while [ "$i" -lt 60 ]; do
        i=$((i + 1))
        last_code=$(curl -sSL --max-time 3 -o /dev/null -w '%{http_code}' "$url" 2>/dev/null || true)
        if [ "$last_code" = "200" ]; then
            echo "[smoke] $label ready after $(( (i - 1) * 2 ))s: HTTP $last_code $url"
            return 0
        fi
        if [ "$i" -eq 1 ] || [ $((i % 5)) -eq 0 ]; then
            echo "[smoke] attempt $i/60: GET $url -> HTTP $last_code"
        fi
        sleep 2
    done
    echo "[smoke] $label is not ready: $url (last HTTP $last_code)" >&2
    docker compose ps >&2
    docker compose logs --tail=50 backend gateway analytics >&2 || true
    return 1
}

echo "[smoke] checking required containers are running"
for service in postgres redis-backend redis-gateway redis-analytics kafka backend gateway analytics; do
    echo "[smoke] container status: $service"
    if ! docker compose ps --status running --services | grep -qx "$service"; then
        echo "[smoke] service is not running: $service" >&2
        docker compose ps >&2
        exit 1
    fi
done
echo "[smoke] all required containers are running"

wait_http "http://localhost:8081/healthz" "gateway"
wait_http "http://localhost:8080/docs/" "backend swagger"
echo "[smoke] smoke check passed"
