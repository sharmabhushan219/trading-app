# Provider status

This package currently contains read-only provider payload decoding and instrument-registry helpers only. It has no live authentication, network client, streaming connection, credential storage, or order-placement API.

v0.59 exercises the normalized stream and persistence contracts using `internal/marketstream/synthetic`. The live broker feed is not available in this release.

 v0.65 adds a separate fixture-only stream replay package at `internal/marketstream/angelonefixture`. Its JSONL envelope is a Trading Gate test format, not the official SmartAPI streaming protocol, and it does not change live-data availability.
