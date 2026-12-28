# Trading Gate v0.65

v0.65 adds an offline, fixture-only Angel One-style quote stream adapter. It uses the existing normalized market pipeline and PostgreSQL sink. The test frame envelope is Trading Gate's own fixture format, not an implementation of the official SmartAPI WebSocket wire protocol.

See `docs/ANGELONE_COMPATIBLE_STREAM_ADAPTER_V065.md` for architecture, replay semantics, and verification instructions.

The fixture command reads local JSONL and token-map files only. No external connection or credential is used.
