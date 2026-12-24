DROP TABLE IF EXISTS cmdb_events;

DROP INDEX IF EXISTS idx_resource_states_drift_status;
ALTER TABLE resource_states
    DROP COLUMN IF EXISTS reported_by,
    DROP COLUMN IF EXISTS drift_fields,
    DROP COLUMN IF EXISTS drift_status,
    DROP COLUMN IF EXISTS observed_configs;

DROP INDEX IF EXISTS idx_resources_model_external_key;
ALTER TABLE resources
    DROP COLUMN IF EXISTS external_key;

DROP INDEX IF EXISTS idx_relations_unique_edge;
