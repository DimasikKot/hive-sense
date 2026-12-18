#!/bin/bash
set -eu

cd "$(dirname "$0")/.."

if [ -x "/c/Users/DKot/protoc/bin/protoc" ] && command -v protoc >/dev/null 2>&1; then
    export PATH="/c/Users/DKot/go/bin:$PATH"
    PROTOC="protoc"
else
    PROTOC="/c/Users/DKot/protoc/bin/protoc"
    export PATH="/c/Users/DKot/protoc/bin:/c/Users/DKot/go/bin:$PATH"
fi

PROTOC_INCLUDE="${PROTOC_INCLUDE:-/c/Users/DKot/protoc/include}"

INCLUDES=(-I ./api)
if [ -d "$PROTOC_INCLUDE" ]; then
    INCLUDES+=(-I "$PROTOC_INCLUDE")
fi

"$PROTOC" "${INCLUDES[@]}" \
  --go_out=./internal/pb --go_opt=paths=source_relative \
  --go-grpc_out=./internal/pb --go-grpc_opt=paths=source_relative \
  ./api/telemetry.proto ./api/backend.proto

"$PROTOC" "${INCLUDES[@]}" \
  --grpc-gateway_out=./internal/pb \
  --grpc-gateway_opt paths=source_relative \
  --grpc-gateway_opt logtostderr=true \
  ./api/backend.proto

"$PROTOC" "${INCLUDES[@]}" \
  --openapiv2_out=./docs/swagger \
  --openapiv2_opt logtostderr=true \
  ./api/backend.proto

echo "generated: internal/pb/*.pb.go, internal/pb/*.pb.gw.go, docs/swagger/backend.swagger.json"
