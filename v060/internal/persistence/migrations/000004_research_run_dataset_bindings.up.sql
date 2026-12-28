CREATE TABLE research_run_dataset_bindings (
    id BIGSERIAL PRIMARY KEY,
    research_run_id VARCHAR(80) NOT NULL,
    artifact_sha256 CHAR(64) NOT NULL CHECK (artifact_sha256 ~ '^[0-9a-f]{64}$'),
    result_sha256 CHAR(64) NOT NULL CHECK (result_sha256 ~ '^[0-9a-f]{64}$'),
    artifact_dataset_id VARCHAR(80) NOT NULL,
    artifact_dataset_sha256 CHAR(64) NOT NULL CHECK (artifact_dataset_sha256 ~ '^[0-9a-f]{64}$'),
    manifest_sha256 CHAR(64) NOT NULL CHECK (manifest_sha256 ~ '^[0-9a-f]{64}$'),
    registered_dataset_id BIGINT NOT NULL REFERENCES historical_datasets(id) ON DELETE RESTRICT,
    dataset_key CHAR(64) NOT NULL CHECK (dataset_key ~ '^[0-9a-f]{64}$'),
    provider VARCHAR(32) NOT NULL,
    instrument VARCHAR(100) NOT NULL,
    interval VARCHAR(12) NOT NULL,
    source_sha256 CHAR(64) NOT NULL CHECK (source_sha256 ~ '^[0-9a-f]{64}$'),
    coverage_start TIMESTAMPTZ NOT NULL,
    coverage_end TIMESTAMPTZ NOT NULL,
    strategy_name VARCHAR(120) NOT NULL,
    strategy_config_sha256 CHAR(64) NOT NULL CHECK (strategy_config_sha256 ~ '^[0-9a-f]{64}$'),
    mode VARCHAR(80) NOT NULL,
    code_version VARCHAR(32) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_research_binding_run_id CHECK (research_run_id ~ '^sha256:[0-9a-f]{64}$'),
    CONSTRAINT ck_research_binding_artifact_dataset_id CHECK (artifact_dataset_id = 'sha256:' || artifact_dataset_sha256),
    CONSTRAINT ck_research_binding_coverage CHECK (coverage_end >= coverage_start),
    CONSTRAINT ux_research_run_dataset_binding_identity UNIQUE (research_run_id, registered_dataset_id)
);
CREATE INDEX idx_research_run_dataset_binding_dataset
    ON research_run_dataset_bindings (registered_dataset_id, created_at DESC);
CREATE INDEX idx_research_run_dataset_binding_checksum
    ON research_run_dataset_bindings (source_sha256);

CREATE FUNCTION reject_research_run_dataset_binding_mutation() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'research run dataset bindings are immutable';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_research_run_dataset_binding_immutable
    BEFORE UPDATE OR DELETE ON research_run_dataset_bindings
    FOR EACH ROW EXECUTE FUNCTION reject_research_run_dataset_binding_mutation();
