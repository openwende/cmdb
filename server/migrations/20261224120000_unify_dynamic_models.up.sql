-- P2 元数据统一（ADR-4）：以 B 套（dynamic_models / dynamic_attributes / resources）
-- 作为唯一元模型主体，吸收 A 套（models / model_attributes）中的模型分组、主线标记、
-- 系统字段与排序信息，随后退役 A 套表及按 model_id 分区的 model_instances。

-- 1. 扩展 dynamic_models：吸收分组与主线元数据
ALTER TABLE dynamic_models
    ADD COLUMN IF NOT EXISTS classification      VARCHAR(50) NOT NULL DEFAULT 'resource',
    ADD COLUMN IF NOT EXISTS group_id            UUID REFERENCES model_groups(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS is_builtin          BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS is_mainline         BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS mainline_scope      VARCHAR(20) NOT NULL DEFAULT 'none',
    ADD COLUMN IF NOT EXISTS mainline_level      INTEGER,
    ADD COLUMN IF NOT EXISTS is_topology_builtin BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS mainline_parent_uid VARCHAR(50);

CREATE INDEX IF NOT EXISTS idx_dynamic_models_group_id
    ON dynamic_models (group_id);
CREATE INDEX IF NOT EXISTS idx_dynamic_models_is_mainline
    ON dynamic_models (is_mainline) WHERE is_mainline = TRUE;
CREATE UNIQUE INDEX IF NOT EXISTS idx_dynamic_models_mainline_level
    ON dynamic_models (mainline_level) WHERE is_mainline = TRUE AND mainline_level IS NOT NULL;

-- 2. 扩展 dynamic_attributes：吸收系统字段标记与排序
ALTER TABLE dynamic_attributes
    ADD COLUMN IF NOT EXISTS is_system  BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS sort_order INT     NOT NULL DEFAULT 0;

-- 3. 存量开发库数据平滑回填（若 A 套表存在且含数据）
DO $$
BEGIN
    IF to_regclass('public.models') IS NOT NULL THEN
        INSERT INTO dynamic_models (
            uid, name, is_paused, description, icon,
            classification, group_id, is_builtin,
            is_mainline, mainline_scope, mainline_level,
            is_topology_builtin, mainline_parent_uid,
            created_at, updated_at
        )
        SELECT
            m.name,
            m.display_name,
            FALSE,
            COALESCE(m.description, ''),
            COALESCE(m.icon, ''),
            COALESCE(NULLIF(m.classification, ''), 'resource'),
            m.group_id,
            COALESCE(m.is_builtin, FALSE),
            COALESCE(m.is_mainline, FALSE),
            COALESCE(NULLIF(m.mainline_scope, ''), 'none'),
            m.mainline_level,
            COALESCE(m.is_topology_builtin, FALSE),
            p.name,
            COALESCE(m.created_at, CURRENT_TIMESTAMP),
            COALESCE(m.updated_at, CURRENT_TIMESTAMP)
        FROM models m
        LEFT JOIN models p ON p.id = m.mainline_parent_model_id
        ON CONFLICT (uid) DO UPDATE SET
            name                = EXCLUDED.name,
            description         = COALESCE(NULLIF(EXCLUDED.description, ''), dynamic_models.description),
            icon                = COALESCE(NULLIF(EXCLUDED.icon, ''), dynamic_models.icon),
            classification      = EXCLUDED.classification,
            group_id            = COALESCE(EXCLUDED.group_id, dynamic_models.group_id),
            is_builtin          = dynamic_models.is_builtin OR EXCLUDED.is_builtin,
            is_mainline         = EXCLUDED.is_mainline,
            mainline_scope      = EXCLUDED.mainline_scope,
            mainline_level      = EXCLUDED.mainline_level,
            is_topology_builtin = EXCLUDED.is_topology_builtin,
            mainline_parent_uid = EXCLUDED.mainline_parent_uid,
            updated_at          = GREATEST(dynamic_models.updated_at, EXCLUDED.updated_at);
    END IF;

    IF to_regclass('public.model_attributes') IS NOT NULL AND to_regclass('public.models') IS NOT NULL THEN
        INSERT INTO dynamic_attributes (
            model_uid, field_uid, field_name, field_type, category,
            is_required, is_unique, is_read_only, is_system, sort_order,
            default_value, placeholder, unit, validators,
            created_at, updated_at
        )
        SELECT
            m.name,
            ma.name,
            ma.display_name,
            ma.field_type,
            'config',
            COALESCE(ma.is_required, FALSE),
            COALESCE(ma.is_unique, FALSE),
            NOT COALESCE(ma.is_editable, TRUE),
            COALESCE(ma.is_system, FALSE),
            COALESCE(ma.sort_order, 0),
            COALESCE(ma.options ->> 'default', ''),
            COALESCE(ma.options ->> 'placeholder', ''),
            COALESCE(ma.options ->> 'unit', ''),
            ma.options,
            COALESCE(ma.created_at, CURRENT_TIMESTAMP),
            COALESCE(ma.updated_at, CURRENT_TIMESTAMP)
        FROM model_attributes ma
        JOIN models m ON m.id = ma.model_id
        ON CONFLICT (model_uid, field_uid) DO UPDATE SET
            is_system  = dynamic_attributes.is_system OR EXCLUDED.is_system,
            sort_order = CASE
                WHEN dynamic_attributes.sort_order = 0 THEN EXCLUDED.sort_order
                ELSE dynamic_attributes.sort_order
            END;
    END IF;
END $$;

-- 4. 退役 A 套元模型表及分区实例表
DROP TABLE IF EXISTS model_instances CASCADE;
DROP TABLE IF EXISTS model_attributes;
DROP TABLE IF EXISTS models;
