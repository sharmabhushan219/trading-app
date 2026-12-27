# v0.54 — Technical audit and integrity hardening

v0.54 begins the post-v0.53 engineering review. It records the architecture and quality baseline, fixes two HTTP request-boundary weaknesses, and makes saved paper-simulation reports non-overwritable.

## Changes

- Added `docs/TECHNICAL_AUDIT_V0.54.md` with the inspected package map, verification results, findings, fixes, and deferred work.
- API JSON requests now require exactly one JSON value. Unknown fields and trailing JSON/data are rejected.
- Browser POST requests to `/api/*` are accepted only when the supplied `Origin` matches the local request host. Requests without an `Origin` remain available for local command-line clients and tests; the web server still binds to loopback only.
- Paper-simulation and multi-session report writers now refuse to overwrite an existing report, create new report files with owner-only permissions, and use nanosecond-resolution automatic filenames.
- Added regression tests for trailing request data, cross-origin POST rejection, same-origin/Origin-less local clients, report no-overwrite behavior, and private report file permissions.

## Verification

Run from the directory containing `go.mod`:

```bash
go test -race -count=1 -p 4 ./...
go vet ./...
go build ./...
go test -cover -p 2 ./internal/...
go mod tidy -diff
tsc --noEmit -p frontend/tsconfig.json
```

The frontend command checks TypeScript compilation. For the exact lockfile toolchain, install dependencies with `cd frontend && npm ci`, then use `npm run check` and `npm run build`.

## Safety boundary

This remains an offline historical research and paper-simulation application. It has no broker authentication, live market-data transport, credential storage, or real order endpoint. Internal simulated paper orders are not external orders.
