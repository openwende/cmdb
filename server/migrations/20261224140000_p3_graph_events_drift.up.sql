-- P3 (ADR-2): Layer-1 trustworthy relation graph, idempotent identity,
-- unified append-only event stream, and desired-vs-actual drift reconciliation.
-- Designed with plain PostgreSQL tables and B-tree indexes sized for ~100k resources.

-- 1. Enforce unique edges in Layer-1 relations graph (eliminating legacy v2 duplicate-edge bug).
DELETE FROM relations a
USING relations b
WHERE a.id > b.id
  AND a.source_id = b.source_id
  AND a.target_id = b.target_id
  AND a.association_uid = b.association_uid;

CREATE UNIQUE INDEX IF NOT EXISTS idx_relations_unique_edge
    ON relations (source_id, target_id, association_uid);

-- 2. Strong identity key for idempotent auto-discovery / collector ingestion.
ALTER TABLE resources
    ADD COLUMN IF NOT EXISTS external_key VARCHAR(255);

CREATE UNIQUE INDEX IF NOT EXISTS idx_resources_model_external_key
    ON resources (model_uid, external_key)
    WHERE external_key IS NOT NULL AND deleted_at IS NULL;

-- 3. Desired vs actual state reconciliation columns on resource_states sidecar table.
ALTER TABLE resource_states
    ADD COLUMN IF NOT EXISTS observed_configs JSONB,
    ADD COLUMN IF NOT EXISTS drift_status     VARCHAR(20)  NOT NULL DEFAULT 'unknown',
    ADD COLUMN IF NOT EXISTS drift_fields     JSONB,
    ADD COLUMN IF NOT EXISTS reported_by      VARCHAR(100) NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_resource_states_drift_status
    ON resource_states (drift_status);

-- 4. Unified append-only CMDB domain event stream (business-scoped per ADR-5).
CREATE TABLE IF NOT EXISTS cmdb_events (
    id          BIGSERIAL PRIMARY KEY,
    event_type  VARCHAR(64)  NOT NULL,
    model_uid   VARCHAR(50)  NOT NULL DEFAULT '',
    resource_id BIGINT       NOT NULL DEFAULT 0,
    business_id BIGINT,
    actor       VARCHAR(100) NOT NULL DEFAULT 'system',
    summary     VARCHAR(500) NOT NULL DEFAULT '',
    payload     JSONB        NOT NULL DEFAULT '{}'::jsonb,
    occurred_at TIMESTAMPTZ  NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_cmdb_events_business_id ON cmdb_events (business_id, id DESC);
CREATE INDEX IF NOT EXISTS idx_cmdb_events_resource    ON cmdb_events (model_uid, resource_id, id DESC);
CREATE INDEX IF NOT EXISTS idx_cmdb_events_type_id     ON cmdb_events (event_type, id DESC);
