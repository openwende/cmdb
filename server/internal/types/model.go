package types

import (
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

// ModelGroup 模型分组定义（承载 dynamic_models 的分组归类）
type ModelGroup struct {
	ID          uuid.UUID `json:"id" db:"id" gorm:"primaryKey;type:uuid;default:gen_random_uuid()"`
	Name        string    `json:"name" db:"name" gorm:"unique"`
	DisplayName string    `json:"display_name" db:"display_name"`
	Description string    `json:"description" db:"description"`
	SortOrder   int       `json:"sort_order" db:"sort_order"`
	IsBuiltin   bool      `json:"is_builtin" db:"is_builtin"`
	ModelCount  int64     `json:"model_count,omitempty" gorm:"column:model_count;->"`
	CreatedAt   time.Time `json:"created_at" db:"created_at"`
	UpdatedAt   time.Time `json:"updated_at" db:"updated_at"`
}

func (ModelGroup) TableName() string {
	return "model_groups"
}

type CreateModelGroupRequest struct {
	Name        string `json:"name" binding:"required"`
	DisplayName string `json:"display_name" binding:"required"`
	Description string `json:"description"`
	SortOrder   int    `json:"sort_order"`
}

type ModelFormField struct {
	Name        string                 `json:"name"`
	DisplayName string                 `json:"display_name"`
	FieldType   string                 `json:"field_type"`
	IsRequired  bool                   `json:"is_required"`
	IsUnique    bool                   `json:"is_unique"`
	IsEditable  bool                   `json:"is_editable"`
	IsSystem    bool                   `json:"is_system"`
	SortOrder   int                    `json:"sort_order"`
	Group       string                 `json:"group,omitempty"`
	Placeholder string                 `json:"placeholder,omitempty"`
	HelpText    string                 `json:"help_text,omitempty"`
	Unit        string                 `json:"unit,omitempty"`
	Default     any                    `json:"default,omitempty"`
	EnumValues  []string               `json:"enum_values,omitempty"`
	Options     map[string]interface{} `json:"options,omitempty"`
}

type MainlineFormContext struct {
	Scope            string `json:"scope"`
	Level            *int   `json:"level,omitempty"`
	ParentModel      string `json:"parent_model,omitempty"`
	RequiresBusiness bool   `json:"requires_business"`
	RequiresParent   bool   `json:"requires_parent"`
}

type ModelPreviewNode struct {
	ModelName    string `json:"model_name"`
	DisplayName  string `json:"display_name"`
	Level        *int   `json:"level,omitempty"`
	IsCurrent    bool   `json:"is_current"`
	IsTopologyUI bool   `json:"is_topology_ui"`
}

// StringArray is a helper for pq.Array
type StringArray []string

func (a *StringArray) Scan(src interface{}) error {
	return (*pq.StringArray)(a).Scan(src)
}
