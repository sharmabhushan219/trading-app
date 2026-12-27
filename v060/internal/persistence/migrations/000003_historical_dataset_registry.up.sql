CREATE TABLE historical_datasets (
    id BIGSERIAL PRIMARY KEY,
    dataset_key CHAR(64) NOT NULL UNIQUE,
    provider VARCHAR(32) NOT NULL,
    instrument VARCHAR(100) NOT NULL,
    interval VARCHAR(12) NOT NULL,
    source_filename VARCHAR(255) NOT NULL,
    source_sha256 CHAR(64) NOT NULL,
    coverage_start TIMESTAMPTZ NOT NULL,
    coverage_end TIMESTAMPTZ NOT NULL,
    candle_count INTEGER NOT NULL CHECK (candle_count > 0),
    source_kind VARCHAR(32) NOT NULL CHECK (source_kind = 'HISTORICAL_CANDLE'),
    volume_status VARCHAR(24) NOT NULL CHECK (volume_status IN ('PROVIDED', 'UNAVAILABLE')),
    status VARCHAR(24) NOT NULL DEFAULT 'REGISTERED' CHECK (status IN ('REGISTERED', 'QUARANTINED')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_historical_dataset_coverage CHECK (coverage_end >= coverage_start),
    CONSTRAINT ck_historical_dataset_checksum CHECK (source_sha256 ~ '^[0-9a-f]{64}$'),
    CONSTRAINT ck_historical_dataset_key CHECK (dataset_key ~ '^[0-9a-f]{64}$')
);
CREATE INDEX idx_historical_datasets_symbol_interval ON historical_datasets (instrument, interval, coverage_start DESC);
CREATE INDEX idx_historical_datasets_provider ON historical_datasets (provider, created_at DESC);
CREATE INDEX idx_historical_datasets_checksum ON historical_datasets (source_sha256);

CREATE TABLE historical_import_runs (
    id BIGSERIAL PRIMARY KEY,
    run_key VARCHAR(64) NOT NULL UNIQUE,
    dataset_id BIGINT REFERENCES historical_datasets(id) ON DELETE RESTRICT,
    provider VARCHAR(32) NOT NULL,
    instrument VARCHAR(100) NOT NULL,
    interval VARCHAR(12) NOT NULL,
    source_filename VARCHAR(255) NOT NULL,
    source_sha256 CHAR(64) NOT NULL,
    requested_from TIMESTAMPTZ NOT NULL,
    requested_to TIMESTAMPTZ NOT NULL,
    csv_valid_rows INTEGER NOT NULL DEFAULT 0 CHECK (csv_valid_rows >= 0),
    events_read INTEGER NOT NULL DEFAULT 0 CHECK (events_read >= 0),
    events_published INTEGER NOT NULL DEFAULT 0 CHECK (events_published >= 0),
    status VARCHAR(24) NOT NULL CHECK (status IN ('STARTED', 'COMPLETED', 'REJECTED', 'FAILED')),
    error_message TEXT NOT NULL DEFAULT '',
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_historical_import_range CHECK (requested_to > requested_from),
    CONSTRAINT ck_historical_import_checksum CHECK (source_sha256 ~ '^[0-9a-f]{64}$')
);
CREATE INDEX idx_historical_import_runs_dataset ON historical_import_runs (dataset_id, started_at DESC);
CREATE INDEX idx_historical_import_runs_symbol_status ON historical_import_runs (instrument, status, started_at DESC);
