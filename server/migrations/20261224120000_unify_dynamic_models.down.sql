-- 回滚 P2 元数据统一：恢复 A 套表结构并移除 B 套新增列。

CREATE TABLE IF NOT EXISTS models (
    id                       UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name                     VARCHAR(100) UNIQUE NOT NULL,
    display_name             VARCHAR(200) NOT NULL,
    classification           VARCHAR(50) NOT NULL,
    group_id                 UUID REFERENCES model_groups(id),
    icon                     VARCHAR(100),
    is_builtin               BOOLEAN DEFAULT FALSE,
    is_mainline              BOOLEAN NOT NULL DEFAULT FALSE,
    mainline_scope           VARCHAR(20) NOT NULL DEFAULT 'none',
    mainline_level           INTEGER,
    is_topology_builtin      BOOLEAN NOT NULL DEFAULT FALSE,
    mainline_parent_model_id UUID REFERENCES models(id) ON DELETE SET NULL,
    description              TEXT,
    created_at               TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
    updated_at               TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_models_group_id ON models (group_id);
CREATE INDEX IF NOT EXISTS idx_models_is_mainline ON models (is_mainline) WHERE is_mainline = TRUE;
CREATE UNIQUE INDEX IF NOT EXISTS idx_models_mainline_level ON models (mainline_level) WHERE is_mainline = TRUE AND mainline_level IS NOT NULL;

CREATE TABLE IF NOT EXISTS model_attributes (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    model_id     UUID REFERENCES models(id) ON DELETE CASCADE,
    name         VARCHAR(100) NOT NULL,
    display_name VARCHAR(200) NOT NULL,
    field_type   VARCHAR(50) NOT NULL,
    is_required  BOOLEAN DEFAULT FALSE,
    is_unique    BOOLEAN DEFAULT FALSE,
    is_editable  BOOLEAN DEFAULT TRUE,
    is_system    BOOLEAN DEFAULT FALSE,
    options      JSONB DEFAULT '{}',
    sort_order   INT DEFAULT 0,
    created_at   TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
    updated_at   TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (model_id, name)
);

CREATE TABLE IF NOT EXISTS model_instances (
    id          UUID NOT NULL DEFAULT gen_random_uuid(),
    model_id    UUID NOT NULL REFERENCES models(id) ON DELETE CASCADE,
    tenant_id   UUID NOT NULL,
    business_id BIGINT,
    properties  JSONB NOT NULL DEFAULT '{}',
    path        LTREE,
    created_by  UUID,
    updated_by  UUID,
    created_at  TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
    deleted_at  TIMESTAMPTZ,
    PRIMARY KEY (id, model_id)
) PARTITION BY LIST (model_id);
CREATE INDEX IF NOT EXISTS idx_model_instances_properties_gin ON model_instances USING GIN  (properties);
CREATE INDEX IF NOT EXISTS idx_model_instances_path_gist      ON model_instances USING GIST (path);
CREATE INDEX IF NOT EXISTS idx_model_instances_tenant         ON model_instances (tenant_id);
CREATE INDEX IF NOT EXISTS idx_model_instances_business       ON model_instances (business_id);
CREATE INDEX IF NOT EXISTS idx_model_instances_deleted        ON model_instances (deleted_at) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_dynamic_models_mainline_level;
DROP INDEX IF EXISTS idx_dynamic_models_is_mainline;
DROP INDEX IF EXISTS idx_dynamic_models_group_id;

ALTER TABLE dynamic_attributes
    DROP COLUMN IF EXISTS sort_order,
    DROP COLUMN IF EXISTS is_system;

ALTER TABLE dynamic_models
    DROP COLUMN IF EXISTS mainline_parent_uid,
    DROP COLUMN IF EXISTS is_topology_builtin,
    DROP COLUMN IF EXISTS mainline_level,
    DROP COLUMN IF EXISTS mainline_scope,
    DROP COLUMN IF EXISTS is_mainline,
    DROP COLUMN IF EXISTS is_builtin,
    DROP COLUMN IF EXISTS group_id,
    DROP COLUMN IF EXISTS classification;
