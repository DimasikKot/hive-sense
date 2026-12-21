#!/bin/sh
set -eu
cd "$(dirname "$0")/.."

API="http://localhost:8080"
GW="http://localhost:8081"
EMAIL="demo@hive-sense.local"
PASSWORD="password123"
STAMP="$(date +%s)-$$"
DEVICE_TOKEN="demo-device-$STAMP"
SERIAL="demo-device-$STAMP"

field() {
    sed -n "s/.*\"$1\":\"\([^\"]*\)\".*/\1/p"
}

now_ts() {
    date -u +%Y-%m-%dT%H:%M:%S.%6NZ
}

auth_token() {
    login_body=$(curl -sS -X POST "$API/api/v1/auth/login" \
        -H 'Content-Type: application/json' \
        -d "{\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\"}" || true)
    token=$(printf '%s' "$login_body" | field token)
    if [ -z "$token" ]; then
        curl -fsS -X POST "$API/api/v1/auth/register" \
            -H 'Content-Type: application/json' \
            -d "{\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\",\"fullName\":\"Demo Beekeeper\"}" >/dev/null
        login_body=$(curl -fsS -X POST "$API/api/v1/auth/login" \
            -H 'Content-Type: application/json' \
            -d "{\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\"}")
        token=$(printf '%s' "$login_body" | field token)
    fi
    printf '%s' "$token"
}

send_telemetry() {
    temp=$1
    humidity=$2
    weight=$3
    ts=$(now_ts)
    curl -fsS -X POST "$GW/api/v1/telemetry" \
        -H 'Content-Type: application/json' \
        -d "{\"token\":\"$DEVICE_TOKEN\",\"timestamp\":\"$ts\",\"temperature_c\":$temp,\"humidity_pct\":$humidity,\"weight_kg\":$weight}" >/dev/null
}

TOKEN=$(auth_token)
if [ -z "$TOKEN" ]; then
    echo "failed to obtain session token" >&2
    exit 1
fi

HIVE_BODY=$(curl -fsS -X POST "$API/api/v1/hives" \
    -H 'Content-Type: application/json' \
    -H "Authorization: Bearer $TOKEN" \
    -d '{"name":"Demo Hive","location":"e2e load"}')
HIVE_ID=$(printf '%s' "$HIVE_BODY" | field id)
if [ -z "$HIVE_ID" ]; then
    echo "failed to create hive" >&2
    exit 1
fi

DEVICE_BODY=$(curl -fsS -X POST "$API/api/v1/devices" \
    -H 'Content-Type: application/json' \
    -H "Authorization: Bearer $TOKEN" \
    -d "{\"serial\":\"$SERIAL\",\"token\":\"$DEVICE_TOKEN\",\"type\":\"combined\"}")
DEVICE_ID=$(printf '%s' "$DEVICE_BODY" | sed -n 's/.*"device":{.*"id":"\([^"]*\)".*/\1/p')
if [ -z "$DEVICE_ID" ]; then
    echo "failed to register device" >&2
    exit 1
fi

curl -fsS -X POST "$API/api/v1/devices/$DEVICE_ID/bind" \
    -H 'Content-Type: application/json' \
    -H "Authorization: Bearer $TOKEN" \
    -d "{\"hiveId\":\"$HIVE_ID\"}" >/dev/null

echo "e2e scenario: hive=$HIVE_ID device=$DEVICE_ID"
send_telemetry 34.0 60.0 30.0
send_telemetry 41.5 65.0 30.0
send_telemetry 34.0 60.0 27.0
sleep 2

ALERTS=$(curl -fsS "$API/api/v1/hives/$HIVE_ID/alerts?limit=20" \
    -H "Authorization: Bearer $TOKEN")
printf '%s' "$ALERTS" | grep -q 'temp_out_of_range' || {
    echo "temperature alert was not created" >&2
    exit 1
}
printf '%s' "$ALERTS" | grep -q 'weight_drop' || {
    echo "weight drop alert was not created" >&2
    exit 1
}
echo "alerts ok"

echo "telemetry load: 60 events"
batch=0
while [ "$batch" -lt 6 ]; do
    pids=""
    j=0
    while [ "$j" -lt 10 ]; do
        n=$((batch * 10 + j))
        temp=$((33 + (n % 3)))
        send_telemetry "$temp.0" 60.0 28.4 &
        pids="$pids $!"
        j=$((j + 1))
    done
    fail=0
    for pid in $pids; do
        wait "$pid" || fail=1
    done
    if [ "$fail" -ne 0 ]; then
        echo "telemetry load failed" >&2
        exit 1
    fi
    batch=$((batch + 1))
done

echo "dashboard api load"
i=0
while [ "$i" -lt 12 ]; do
    curl -fsS "$API/api/v1/hives/$HIVE_ID/state" \
        -H "Authorization: Bearer $TOKEN" >/dev/null
    curl -fsS "$API/api/v1/hives/$HIVE_ID/alerts?limit=5" \
        -H "Authorization: Bearer $TOKEN" >/dev/null
    i=$((i + 1))
done

sleep 2
STATE=$(curl -fsS "$API/api/v1/hives/$HIVE_ID/state" \
    -H "Authorization: Bearer $TOKEN")
printf '%s' "$STATE" | grep -q 'temperatureC' || {
    echo "hive state has no temperature" >&2
    exit 1
}
printf '%s' "$STATE" | grep -q 'weightKg' || {
    echo "hive state has no weight" >&2
    exit 1
}

echo "e2e load passed"
