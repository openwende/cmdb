package storage

import (
	"fmt"

	"gorm.io/gorm"
)

// SeedBuiltins 是内置数据的统一 seed 入口。
//
// 约定:表结构由 canonical 迁移(golang-migrate)负责创建,本函数只负责向已存在的表写入
// 内置/默认数据,且全部幂等(ON CONFLICT / 先查后插 / FirstOrCreate),可在每次启动无条件调用。
func SeedBuiltins(db *gorm.DB) error {
	if err := seedBuiltinModelGroups(db); err != nil {
		return fmt.Errorf("seed builtin model groups: %w", err)
	}
	if err := seedBuiltinServiceCategories(db); err != nil {
		return fmt.Errorf("seed builtin service categories: %w", err)
	}
	if err := createDefaultResourceDirectory(db); err != nil {
		return fmt.Errorf("seed default resource directory: %w", err)
	}
	if err := seedBuiltinData(db); err != nil {
		return fmt.Errorf("seed builtin association types: %w", err)
	}
	if err := seedBuiltinDynamicAttributes(db); err != nil {
		return fmt.Errorf("seed builtin dynamic attributes: %w", err)
	}
	return nil
}

// SeedAuthUsers creates the demo accounts, whose passwords are in the source code.
// Production deployments use EnsureInitialAdmin instead.
func SeedAuthUsers(db *gorm.DB) error {
	return seedDefaultAuthUsers(db)
}
