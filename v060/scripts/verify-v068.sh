#!/usr/bin/env bash
set -Eeuo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

if [[ ! -f go.mod ]]; then
  echo "ERROR: run this script from the Trading Gate v060 project overlay; go.mod was not found at $ROOT" >&2
  exit 2
fi
if [[ ! -f VERSION ]] || [[ "$(tr -d '\r\n' < VERSION)" != "0.68" ]]; then
  echo "ERROR: expected VERSION to contain 0.68" >&2
  exit 2
fi

mkdir -p output/release
chmod 700 output/release
umask 077
stamp="$(date -u +%Y%m%dT%H%M%SZ)"
log="output/release/v068-verification-${stamp}.log"

exec > >(tee "$log") 2>&1

echo "Trading Gate v0.68 local verification"
echo "UTC started: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
echo "Project root: $ROOT"
echo "Go module: $(go env GOMOD)"
echo "Version: $(tr -d '\r\n' < VERSION)"
echo "Mode: OFFLINE / SYNTHETIC-COMPATIBLE / PAPER-ONLY"
echo "This script does not connect to PostgreSQL, a broker, or an external service."

echo
echo "[1/3] go test -race -count=1 -p 4 ./..."
go test -race -count=1 -p 4 ./...

echo
echo "[2/3] go vet ./..."
go vet ./...

echo
echo "[3/3] go build ./..."
go build ./...

echo
echo "RESULT: PASS"
echo "UTC finished: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
echo "Evidence log: $ROOT/$log"
echo "NOTE: This verifies Go packages only. Complete database, dashboard and release-hygiene checks using docs/V068_FINAL_ACCEPTANCE.md."
