# Install v0.61 overlay

1. Work from the complete `v060` project directory.
2. Keep the PostgreSQL container and volume running. Do not use `docker compose down -v`.
3. Extract this overlay into `v060` with `unzip -o ... -d .`.
4. Confirm `go.mod`, `go.sum`, `.env` exclusion and existing migration files were not overwritten. This overlay does not contain `go.mod`, `go.sum`, or `.env`.
5. Load the existing DB URL from `../v059/.env` in the shell and export `TRADING_GATE_DATABASE_URL`.
6. Run `go run ./cmd/tgdb migrate-up`, then `go run ./cmd/tgdb version`; expected version is 3 and dirty=false.
7. Run the full Go tests, vet and build before the capture smoke test.

This is an overlay, not a standalone project archive. Existing source files with
matching paths are intentionally updated; the new SQL migration is additive.
