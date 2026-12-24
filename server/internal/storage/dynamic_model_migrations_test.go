package storage

import (
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestMigrateRuntimeSupportTablesCreatesRequiredTables(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite db: %v", err)
	}

	if err := MigrateRuntimeSupportTables(db); err != nil {
		t.Fatalf("migrate runtime support tables: %v", err)
	}
	if err := seedBuiltinModelGroups(db); err != nil {
		t.Fatalf("seed builtin model groups: %v", err)
	}
	if err := seedBuiltinData(db); err != nil {
		t.Fatalf("seed builtin data: %v", err)
	}

	for _, table := range []string{"model_groups", "dynamic_models", "dynamic_attributes", "association_types", "model_associations", "relations"} {
		if !db.Migrator().HasTable(table) {
			t.Fatalf("expected table %s to exist", table)
		}
	}

	var assocCount int64
	if err := db.Table("association_types").Count(&assocCount).Error; err != nil {
		t.Fatalf("count association types: %v", err)
	}
	if assocCount != int64(len(BuiltinAssociationTypes)) {
		t.Fatalf("expected %d association types, got %d", len(BuiltinAssociationTypes), assocCount)
	}

	var groupCount int64
	if err := db.Table("model_groups").Count(&groupCount).Error; err != nil {
		t.Fatalf("count model groups: %v", err)
	}
	if groupCount != 3 {
		t.Fatalf("expected 3 builtin model groups, got %d", groupCount)
	}
}

func TestMigrateRuntimeSupportTablesCreatesResourceInstanceTables(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite db: %v", err)
	}

	if err := MigrateRuntimeSupportTables(db); err != nil {
		t.Fatalf("migrate runtime support tables: %v", err)
	}

	for _, table := range []string{"resources", "resource_states", "resource_histories"} {
		if !db.Migrator().HasTable(table) {
			t.Fatalf("expected table %s to exist", table)
		}
	}
}

func TestSeedBuiltinDynamicAttributesPopulatesBuiltinModelsDirectly(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite db: %v", err)
	}

	if err := MigrateRuntimeSupportTables(db); err != nil {
		t.Fatalf("migrate runtime support tables: %v", err)
	}
	if err := seedBuiltinDynamicAttributes(db); err != nil {
		t.Fatalf("seed builtin dynamic attributes: %v", err)
	}
	// Idempotent second run
	if err := seedBuiltinDynamicAttributes(db); err != nil {
		t.Fatalf("re-seed builtin dynamic attributes: %v", err)
	}

	type seededAttribute struct {
		ModelUID   string
		FieldUID   string
		FieldName  string
		FieldType  string
		IsRequired bool
		IsReadOnly bool
		IsSystem   bool
		SortOrder  int
	}

	checks := []struct {
		modelUID string
		fieldUID string
		wantName string
	}{
		{"business", "bk_biz_name", "业务名称"},
		{"set", "bk_set_name", "集群名称"},
		{"module", "bk_module_name", "模块名称"},
		{"host", "bk_host_innerip", "内网 IPv4"},
	}

	for _, check := range checks {
		var row seededAttribute
		if err := db.Table("dynamic_attributes").
			Where("model_uid = ? AND field_uid = ?", check.modelUID, check.fieldUID).
			First(&row).Error; err != nil {
			t.Fatalf("expected builtin attribute %s.%s: %v", check.modelUID, check.fieldUID, err)
		}
		if row.FieldName != check.wantName {
			t.Fatalf("expected %s.%s name %q, got %q", check.modelUID, check.fieldUID, check.wantName, row.FieldName)
		}
		if !row.IsSystem {
			t.Fatalf("expected %s.%s to be marked is_system", check.modelUID, check.fieldUID)
		}
		if row.SortOrder <= 0 {
			t.Fatalf("expected %s.%s sort_order > 0, got %d", check.modelUID, check.fieldUID, row.SortOrder)
		}
	}
}

func TestMigrateRuntimeResourceSupportTablesCreatesDefaultDirectory(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite db: %v", err)
	}

	if err := MigrateRuntimeResourceSupportTables(db); err != nil {
		t.Fatalf("migrate runtime resource support tables: %v", err)
	}
	if err := createDefaultResourceDirectory(db); err != nil {
		t.Fatalf("seed default resource directory: %v", err)
	}

	// 注：resource_pool_hosts 已于阶段2-S4 退役（资源池归属在 host_node_memberships）
	if !db.Migrator().HasTable("resource_directories") {
		t.Fatalf("expected table resource_directories to exist")
	}

	type defaultDirectory struct {
		Name      string
		Path      string
		IsDefault bool
	}

	var directory defaultDirectory
	if err := db.Table("resource_directories").Where("is_default = ?", true).First(&directory).Error; err != nil {
		t.Fatalf("query default directory: %v", err)
	}

	if directory.Name != "默认目录" {
		t.Fatalf("expected default directory name 默认目录, got %s", directory.Name)
	}
	if directory.Path != "/默认目录" {
		t.Fatalf("expected default directory path /默认目录, got %s", directory.Path)
	}
	if !directory.IsDefault {
		t.Fatalf("expected queried directory to be default")
	}
}
