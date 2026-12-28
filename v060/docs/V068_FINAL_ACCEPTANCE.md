# v0.68 Offline MVP — final acceptance plan

## Purpose

v0.68 is a release/acceptance milestone, not another feature-building cycle. It consolidates and verifies the existing system from v0.59–v0.67 and the established v0.1–v0.58 research and simulation capabilities.

## Acceptance matrix

| ID | Acceptance item | Existing evidence | v0.68 action | Pass condition |
|---|---|---|---|---|
| A01 | Project root and version | Existing `go.mod`; version overlay | Confirm root and `VERSION` | `go env GOMOD` resolves to `v060/go.mod`; VERSION is 0.68 |
| A02 | Go correctness | Prior full suite passed at v0.67 | Run `bash scripts/verify-v068.sh` | Race tests, vet and build all exit 0 |
| A03 | Database integrity | v0.67 reported migration 4, clean | Run `go run ./cmd/tgdb version` with existing local DB environment | Version 4, dirty=false; no migration applied by v0.68 |
| A04 | Dataset and research safeguards | v0.61–v0.64 APIs and fail-closed guards | Exercise existing read-only readiness/binding/trace commands against known fixtures | Incomplete/short fixture remains exploratory or blocked; no synthetic artifact is promoted |
| A05 | Stream recovery | v0.66–v0.67 fixture outputs | Repeat the documented v0.67 missing-local-checkpoint recovery test only if its evidence needs revalidation | Database cursor reconciles; no duplicate rows are published |
| A06 | Dashboard/server smoke test | Existing Gin/React app | Start existing server and inspect core routes | `/`, `/api/config`, historical datasets and market-data API respond as expected; no new UI is required |
| A07 | Offline boundary | Architecture and synthetic fixture design | Review commands, docs and runtime behavior | No broker credentials, account session, live feed, external order call or live orders |
| A08 | Release hygiene | Existing `.env` and local outputs are outside source overlay | Review release contents before sharing/archiving | No `.env`, credentials, local DB volume, checkpoints or private datasets in a distributable archive |
| A09 | Research validity statement | Existing readiness and audit outputs | Record limitations explicitly | Strategy validation remains `NOT_ESTABLISHED` unless new sufficient eligible evidence proves otherwise |

## Commands

From `~/Desktop/Projects/Trading-App/Trading-App/v060`:

```bash
pwd
go env GOMOD
cat VERSION
bash scripts/verify-v068.sh
```

Database check, using the existing environment without printing it:

```bash
set -a
source ../v059/.env
set +a
export TRADING_GATE_DATABASE_URL="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@127.0.0.1:5433/${POSTGRES_DB}?sslmode=disable"
go run ./cmd/tgdb version
```

Expected database result based on the current baseline: migration version 4, `dirty=false`. Do not run `docker compose down -v`, drop/recreate the database, reset the schema, or delete checkpoints as part of acceptance.

Server smoke test in one terminal:

```bash
GIN_MODE=release go run ./cmd/tgweb --require-database
```

In another terminal:

```bash
curl -fsS http://127.0.0.1:8090/ >/dev/null
curl -fsS http://127.0.0.1:8090/api/config
curl -fsS http://127.0.0.1:8090/api/historical-datasets
curl -fsS 'http://127.0.0.1:8090/api/market-data/events?limit=5'
```

Stop the foreground server with Ctrl+C. If port 8090 is already in use, inspect the existing process rather than starting a second copy.

## Acceptance decision

Record each item as PASS, FAIL or NOT RUN with the actual output/log reference. The v0.68 release is accepted only when A01–A08 pass. A09 is a mandatory truthful status statement, not a requirement to manufacture research approval.

A software release can be accepted while strategy validity remains `NOT_ESTABLISHED`. These are separate conclusions.
