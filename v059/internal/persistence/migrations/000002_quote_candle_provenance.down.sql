DROP INDEX idx_candles_provider_interval_start;
ALTER TABLE candles
    DROP CONSTRAINT ck_candles_volume_status,
    DROP CONSTRAINT ck_candles_source_event_count,
    DROP COLUMN source_event_digest,
    DROP COLUMN source_event_count,
    DROP COLUMN volume_status,
    DROP COLUMN source_kind;
