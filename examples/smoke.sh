#!/usr/bin/env bash
# Clean rebuild + health/business smoke for actility-thingpark 0.1.0 (test environment,
# temporary lifecycle). Only creates/removes its own temp directory.
set -euo pipefail
cd "$(dirname "$0")/.."
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
export GOFLAGS=-mod=readonly
go vet ./...
go test -count=1 ./...
go build -buildvcs=false -o "$work/check-image" ./cmd/check-image
"$work/check-image" linux/amd64 < examples/inspect-amd64.json
"$work/check-image" linux/arm64 < examples/inspect-arm64.json
if "$work/check-image" linux/amd64 < examples/inspect-invalid-null.json; then
  echo "invalid sample unexpectedly accepted" >&2; exit 1
fi
echo "smoke ok: actility-thingpark 0.1.0"
