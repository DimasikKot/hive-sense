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
ALERTS=""
TOKEN=""

field() {
    sed -n "s/.*\"$1\":\"\([^\"]*\)\".*/\1/p"
}

now_ts() {
    date -u +%Y-%m-%dT%H:%M:%S.%6NZ
}

auth_token() {
    echo "[e2e] authenticating demo user: $EMAIL"
    login_body=$(curl -sS -X POST "$API/api/v1/auth/login" \
        -H 'Content-Type: application/json' \
        -d "{\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\"}" || true)
    token=$(printf '%s' "$login_body" | field token)
    if [ -n "$token" ]; then
        echo "[e2e] login succeeded"
        TOKEN="$token"
        return 0
    fi

    echo "[e2e] login failed; registering demo user"
    curl -fsS -X POST "$API/api/v1/auth/register" \
        -H 'Content-Type: application/json' \
        -d "{\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\",\"fullName\":\"Demo Beekeeper\"}" >/dev/null
    echo "[e2e] user registered; logging in"
    login_body=$(curl -fsS -X POST "$API/api/v1/auth/login" \
        -H 'Content-Type: application/json' \
        -d "{\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\"}")
    token=$(printf '%s' "$login_body" | field token)
    if [ -z "$token" ]; then
        echo "[e2e] failed to obtain session token" >&2
        exit 1
    fi
    echo "[e2e] login succeeded"
    TOKEN="$token"
}

send_telemetry() {
    temp=$1
    humidity=$2
    weight=$3
    ts=$(now_ts)
    echo "[e2e] POST $GW/api/v1/telemetry temperature_c=$temp humidity_pct=$humidity weight_kg=$weight timestamp=$ts"
    response=$(curl -fsS -X POST "$GW/api/v1/telemetry" \
        -H 'Content-Type: application/json' \
        -d "{\"token\":\"$DEVICE_TOKEN\",\"timestamp\":\"$ts\",\"temperature_c\":$temp,\"humidity_pct\":$humidity,\"weight_kg\":$weight}") || {
        echo "[e2e] telemetry request failed for temperature_c=$temp" >&2
        return 1
    }
    echo "[e2e] telemetry accepted: $response"
}

wait_for_alerts() {
    attempt=0
    while [ "$attempt" -lt 30 ]; do
        attempt=$((attempt + 1))
        if ! ALERTS=$(curl -fsS "$API/api/v1/hives/$HIVE_ID/alerts?limit=20" \
            -H "Authorization: Bearer $TOKEN"); then
            echo "[e2e] alerts request failed (attempt $attempt/30); retrying" >&2
            sleep 1
            continue
        fi

        missing=""
        printf '%s' "$ALERTS" | grep -q 'temp_out_of_range' || missing="$missing temp_out_of_range"
        printf '%s' "$ALERTS" | grep -q 'weight_drop' || missing="$missing weight_drop"
        if [ -z "$missing" ]; then
            echo "[e2e] alerts ready after ${attempt}s: temp_out_of_range, weight_drop"
            return 0
        fi
        echo "[e2e] waiting for alerts (attempt $attempt/30), missing:${missing}"
        sleep 1
    done

    echo "[e2e] timed out waiting for alerts" >&2
    echo "[e2e] last alerts response: $ALERTS" >&2
    docker compose logs --tail=80 analytics gateway backend >&2 || true
    return 1
}

auth_token
if [ -z "$TOKEN" ]; then
    echo "[e2e] failed to obtain session token" >&2
    exit 1
fi

echo "[e2e] POST $API/api/v1/hives name='Demo Hive' location='e2e load'"
HIVE_BODY=$(curl -fsS -X POST "$API/api/v1/hives" \
    -H 'Content-Type: application/json' \
    -H "Authorization: Bearer $TOKEN" \
    -d '{"name":"Demo Hive","location":"e2e load"}')
HIVE_ID=$(printf '%s' "$HIVE_BODY" | field id)
if [ -z "$HIVE_ID" ]; then
    echo "[e2e] failed to create hive" >&2
    exit 1
fi
echo "[e2e] hive created: $HIVE_ID"

echo "[e2e] POST $API/api/v1/devices serial=$SERIAL type=combined"
DEVICE_BODY=$(curl -fsS -X POST "$API/api/v1/devices" \
    -H 'Content-Type: application/json' \
    -H "Authorization: Bearer $TOKEN" \
    -d "{\"serial\":\"$SERIAL\",\"token\":\"$DEVICE_TOKEN\",\"type\":\"combined\"}")
DEVICE_ID=$(printf '%s' "$DEVICE_BODY" | sed -n 's/.*"device":{.*"id":"\([^"]*\)".*/\1/p')
if [ -z "$DEVICE_ID" ]; then
    echo "[e2e] failed to register device" >&2
    exit 1
fi
echo "[e2e] device registered: $DEVICE_ID"

echo "[e2e] POST $API/api/v1/devices/$DEVICE_ID/bind hiveId=$HIVE_ID"
BIND_BODY=$(curl -fsS -X POST "$API/api/v1/devices/$DEVICE_ID/bind" \
    -H 'Content-Type: application/json' \
    -H "Authorization: Bearer $TOKEN" \
    -d "{\"hiveId\":\"$HIVE_ID\"}")
echo "[e2e] device bound: $BIND_BODY"

echo "[e2e] scenario: hive=$HIVE_ID device=$DEVICE_ID"
echo "[e2e] sending control telemetry for alert rules"
send_telemetry 34.0 60.0 30.0
send_telemetry 41.5 65.0 30.0
send_telemetry 34.0 60.0 27.0

wait_for_alerts
printf '%s' "$ALERTS" | grep -q 'temp_out_of_range' || {
    echo "temperature alert was not created" >&2
    exit 1
}
printf '%s' "$ALERTS" | grep -q 'weight_drop' || {
    echo "weight drop alert was not created" >&2
    exit 1
}
echo "[e2e] alert checks passed"

echo "[e2e] telemetry load: 60 events (6 batches x 10)"
batch=0
while [ "$batch" -lt 6 ]; do
    echo "[e2e] telemetry batch $((batch + 1))/6: sending 10 events"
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
        echo "[e2e] telemetry load failed in batch $((batch + 1))" >&2
        docker compose logs --tail=80 analytics gateway backend >&2 || true
        exit 1
    fi
    echo "[e2e] telemetry batch $((batch + 1))/6 accepted"
    batch=$((batch + 1))
done

echo "[e2e] dashboard api load: 12 iterations"
i=0
while [ "$i" -lt 12 ]; do
    i=$((i + 1))
    echo "[e2e] dashboard $i/12: GET $API/api/v1/hives/$HIVE_ID/state"
    if ! curl -fsS "$API/api/v1/hives/$HIVE_ID/state" \
        -H "Authorization: Bearer $TOKEN" >/dev/null; then
        echo "[e2e] dashboard state request failed" >&2
        exit 1
    fi
    echo "[e2e] dashboard $i/12: GET $API/api/v1/hives/$HIVE_ID/alerts?limit=5"
    if ! curl -fsS "$API/api/v1/hives/$HIVE_ID/alerts?limit=5" \
        -H "Authorization: Bearer $TOKEN" >/dev/null; then
        echo "[e2e] dashboard alerts request failed" >&2
        exit 1
    fi
done
echo "[e2e] dashboard api load passed"

echo "[e2e] GET $API/api/v1/hives/$HIVE_ID/state"
STATE=$(curl -fsS "$API/api/v1/hives/$HIVE_ID/state" \
    -H "Authorization: Bearer $TOKEN")
echo "[e2e] hive state: $STATE"
printf '%s' "$STATE" | grep -q 'temperatureC' || {
    echo "[e2e] hive state has no temperature" >&2
    exit 1
}
printf '%s' "$STATE" | grep -q 'weightKg' || {
    echo "[e2e] hive state has no weight" >&2
    exit 1
}

echo "[e2e] load passed"
