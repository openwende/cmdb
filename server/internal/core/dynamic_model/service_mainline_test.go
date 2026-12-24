package dynamic_model

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/openwende/cmdb/server/internal/core/mainline"
	"github.com/openwende/cmdb/server/internal/storage"
	"github.com/openwende/cmdb/server/internal/types"
)

func setupUnifiedModelTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	require.NoError(t, storage.MigrateRuntimeSupportTables(db))
	require.NoError(t, storage.MigrateRuntimeServiceCategorySupportTables(db))
	require.NoError(t, storage.MigrateRuntimeResourceSupportTables(db))
	require.NoError(t, db.Exec(`
		CREATE TABLE IF NOT EXISTS model_unique_rules (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			model_uid TEXT NOT NULL,
			name TEXT NOT NULL,
			is_default BOOLEAN NOT NULL DEFAULT FALSE,
			is_auxiliary BOOLEAN NOT NULL DEFAULT FALSE,
			enabled BOOLEAN NOT NULL DEFAULT TRUE,
			ignore_if_all_empty BOOLEAN NOT NULL DEFAULT TRUE,
			description TEXT,
			created_by TEXT,
			updated_by TEXT,
			created_at DATETIME,
			updated_at DATETIME,
			deleted_at DATETIME
		)
	`).Error)
	require.NoError(t, db.Exec(`
		CREATE TABLE IF NOT EXISTS model_unique_rule_fields (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			rule_id INTEGER NOT NULL,
			field_uid TEXT NOT NULL,
			sort_order INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME
		)
	`).Error)
	require.NoError(t, db.Exec(`
		CREATE TABLE IF NOT EXISTS mainline_instances (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			model_name TEXT NOT NULL,
			business_id BIGINT NOT NULL,
			parent_id BIGINT,
			ref_id TEXT NOT NULL,
			name TEXT NOT NULL,
			path TEXT NOT NULL,
			level INTEGER NOT NULL,
			sort_order INTEGER NOT NULL DEFAULT 0,
			is_default BOOLEAN NOT NULL DEFAULT FALSE,
			extra TEXT DEFAULT '{}',
			created_at DATETIME,
			updated_at DATETIME,
			deleted_at DATETIME
		)
	`).Error)
	require.NoError(t, storage.SeedBuiltins(db))
	require.NoError(t, mainline.NewService(db).EnsureBuiltinModels(context.Background()))
	return db
}

func TestCreateModelSupportsCustomMainlineMetadataAndDefaultGroup(t *testing.T) {
	db := setupUnifiedModelTestDB(t)
	svc := NewService(db)
	ctx := context.Background()

	level := 3
	parentUID := "set"
	model := &types.DynamicModel{
		UID:               "rack",
		Name:              "机架",
		Classification:    "business",
		IsMainline:        true,
		MainlineScope:     types.MainlineScopeBusiness,
		MainlineLevel:     &level,
		MainlineParentUID: &parentUID,
	}
	require.NoError(t, svc.CreateModel(ctx, model))
	require.NotNil(t, model.GroupID)

	loaded, err := svc.GetModel(ctx, "rack")
	require.NoError(t, err)
	require.True(t, loaded.IsMainline)
	require.Equal(t, "set", *loaded.MainlineParentUID)
	require.Equal(t, 3, *loaded.MainlineLevel)
	require.Equal(t, "custom_models", loaded.GroupName)
	require.Equal(t, "自定义模型", loaded.GroupDisplayName)
}

func TestCreateModelRejectsModuleChildrenAndDuplicateLevels(t *testing.T) {
	db := setupUnifiedModelTestDB(t)
	svc := NewService(db)
	ctx := context.Background()

	level3 := 3
	moduleUID := "module"
	err := svc.CreateModel(ctx, &types.DynamicModel{
		UID:               "pod_group",
		Name:              "Pod组",
		Classification:    "business",
		IsMainline:        true,
		MainlineScope:     types.MainlineScopeBusiness,
		MainlineLevel:     &level3,
		MainlineParentUID: &moduleUID,
	})
	require.ErrorContains(t, err, "cannot be attached under module")

	level1 := 1
	bizUID := "business"
	err = svc.CreateModel(ctx, &types.DynamicModel{
		UID:               "dup_set",
		Name:              "重复层级",
		Classification:    "business",
		IsMainline:        true,
		MainlineScope:     types.MainlineScopeBusiness,
		MainlineLevel:     &level1,
		MainlineParentUID: &bizUID,
	})
	require.ErrorContains(t, err, "already used")
}

func TestCreateModelGroupAndAssignExplicitGroupAndCount(t *testing.T) {
	db := setupUnifiedModelTestDB(t)
	svc := NewService(db)
	ctx := context.Background()

	group, err := svc.CreateModelGroup(ctx, &types.CreateModelGroupRequest{
		Name:        "database_assets",
		DisplayName: "数据库资产",
		Description: "数据库相关模型",
		SortOrder:   40,
	})
	require.NoError(t, err)

	model := &types.DynamicModel{
		UID:            "mysql_instance",
		Name:           "MySQL 实例",
		Classification: "application",
		GroupID:        &group.ID,
	}
	require.NoError(t, svc.CreateModel(ctx, model))

	groups, err := svc.ListModelGroups(ctx)
	require.NoError(t, err)
	found := false
	for _, g := range groups {
		if g.Name == "database_assets" {
			found = true
			require.Equal(t, int64(1), g.ModelCount)
		}
	}
	require.True(t, found)
}

func TestCreateAttributePreservesSortOrderSystemAndValidators(t *testing.T) {
	db := setupUnifiedModelTestDB(t)
	svc := NewService(db)
	ctx := context.Background()

	require.NoError(t, svc.CreateModel(ctx, &types.DynamicModel{
		UID:  "switch",
		Name: "交换机",
	}))

	validators, err := json.Marshal(types.FieldValidators{EnumValues: []string{"ap", "eu"}})
	require.NoError(t, err)

	require.NoError(t, svc.CreateAttribute(ctx, &types.DynamicAttribute{
		ModelUID:     "switch",
		FieldUID:     "region",
		FieldName:    "区域",
		FieldType:    "enum",
		IsRequired:   true,
		IsUnique:     true,
		IsReadOnly:   true,
		IsSystem:     false,
		SortOrder:    12,
		DefaultValue: "ap",
		Placeholder:  "请选择区域",
		Validators:   validators,
	}))

	attrs, err := svc.ListAttributes(ctx, "switch")
	require.NoError(t, err)
	require.Len(t, attrs, 1)
	require.Equal(t, "config", attrs[0].Category)
	require.True(t, attrs[0].IsReadOnly)
	require.Equal(t, 12, attrs[0].SortOrder)
	require.Equal(t, "ap", attrs[0].DefaultValue)
}

func TestUpsertInstanceWithMainlineSyncsMainlineTree(t *testing.T) {
	db := setupUnifiedModelTestDB(t)
	svc := NewService(db)
	ctx := context.Background()

	// Seed parent business & set mainline nodes
	require.NoError(t, db.Exec(`
		INSERT INTO mainline_instances (id, model_name, business_id, parent_id, ref_id, name, path, level, sort_order, is_default, extra)
		VALUES
			(1, 'business', 1001, NULL, '1001', 'biz-a', 'business_1001', 0, 0, FALSE, '{}'),
			(2, 'set', 1001, 1, '10', 'set-a', 'business_1001.set_10', 1, 0, FALSE, '{}')
	`).Error)

	level3 := 3
	parentUID := "set"
	require.NoError(t, svc.CreateModel(ctx, &types.DynamicModel{
		UID:               "rack",
		Name:              "机架",
		Classification:    "business",
		IsMainline:        true,
		MainlineScope:     types.MainlineScopeBusiness,
		MainlineLevel:     &level3,
		MainlineParentUID: &parentUID,
	}))

	bizID := uint64(1001)
	parentRef := "10"
	resID, err := svc.UpsertInstanceWithMainline(
		ctx,
		"rack",
		nil,
		map[string]interface{}{"name": "rack-01", "sort_order": 5},
		&bizID,
		&parentRef,
		nil,
	)
	require.NoError(t, err)
	require.NotZero(t, resID)

	var node types.MainlineInstance
	require.NoError(t, db.Where("model_name = ? AND name = ?", "rack", "rack-01").First(&node).Error)
	require.Equal(t, uint64(1001), node.BusinessID)
	require.Equal(t, 3, node.Level)
	require.Equal(t, 5, node.SortOrder)
}
