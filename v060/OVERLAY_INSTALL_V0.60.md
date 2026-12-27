# Apply the v0.60 overlay

1. Stop any running `go run ./cmd/tgsynthstream` process. The dashboard server may remain running; no server assets are changed.
2. From the existing `v059` directory, make a local copy of `cmd/tgsynthstream/main.go` if you want a manual rollback.
3. Extract this ZIP into the existing `v059` directory, preserving paths. Do not extract it into a new nested project directory.
4. Do not replace `.env`, `go.mod`, `go.sum`, the PostgreSQL volume, or any database files. This release introduces no SQL migration.
5. Run the targeted checks and then the full Go checks listed in `README_V0.60.md`.

The overlay only adds the market-pipeline packages and v0.60 documentation, and replaces the synthetic stream CLI so it uses the new pipeline.
