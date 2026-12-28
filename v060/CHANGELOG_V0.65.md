# v0.65 — Offline Angel One-compatible stream adapter architecture

- Added `internal/marketstream/angelonefixture`, implementing the provider-neutral `QuoteStreamProvider` contract with local simulated frames only.
- Added strict JSONL fixture decoding and an explicit token-to-canonical-instrument mapping.
- Added timestamp normalization, quote validation, subscription filtering and callback error propagation.
- Added scripted connected/disconnected/reconnected/stopped state transitions, heartbeat accounting and a configurable reconnect limit.
- Added `cmd/tgangelonefixture` to replay local frames through the existing market pipeline into PostgreSQL.
- Added fixture data, race tests, integration tests, and installation/run documentation.
- No schema migration, network client, authentication, credential handling, broker session, or order API was added.
