ALTER TABLE candles
    ADD COLUMN source_kind VARCHAR(32) NOT NULL DEFAULT 'LEGACY_UNKNOWN',
    ADD COLUMN volume_status VARCHAR(24) NOT NULL DEFAULT 'UNKNOWN',
    ADD COLUMN source_event_count INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN source_event_digest VARCHAR(64) NOT NULL DEFAULT '';

ALTER TABLE candles
    ADD CONSTRAINT ck_candles_source_event_count CHECK (source_event_count >= 0),
    ADD CONSTRAINT ck_candles_volume_status CHECK (volume_status IN ('UNKNOWN', 'PROVIDED', 'UNAVAILABLE'));

CREATE INDEX idx_candles_provider_interval_start ON candles (provider, interval, candle_start DESC);
