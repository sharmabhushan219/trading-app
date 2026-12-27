# Installing the v0.60.1 overlay

Apply this overlay from the complete `v060` Go module root. Do not extract it
into a blank directory.

```bash
unzip -o ~/Desktop/Projects/Trading-App/Trading_Gate_v0.60.1_historical_capture_overlay.zip -d .
```

The overlay intentionally does not replace `go.mod`, `go.sum`, `.env`, Docker
configuration, or existing migrations. It requires the existing v0.60 project
and PostgreSQL migration version 2.

Then run:

```bash
go test -race -count=1 ./internal/marketpipe/...
go vet ./internal/marketpipe/...
go build ./internal/marketpipe/...
go test -race -count=1 -p 4 ./...
go vet ./...
go build ./...
```

See `README_V0.60.1.md` for the offline historical CSV capture command.
