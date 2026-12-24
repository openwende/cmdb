package dynamic_model

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/openwende/cmdb/server/internal/auth"
	"github.com/openwende/cmdb/server/internal/core/mainline"
	"github.com/openwende/cmdb/server/internal/types"
	"github.com/openwende/cmdb/server/pkg/apperrors"
)

// ModelSchemaService 管理动态模型与其属性的 schema（分组 + 模型 CRUD + 属性 CRUD）。
type ModelSchemaService interface {
	// 模型分组 CRUD
	ListModelGroups(ctx context.Context) ([]types.ModelGroup, error)
	CreateModelGroup(ctx context.Context, req *types.CreateModelGroupRequest) (*types.ModelGroup, error)

	// 模型 CRUD
	CreateModel(ctx context.Context, model *types.DynamicModel) error
	ListModels(ctx context.Context) ([]types.DynamicModel, error)
	GetModel(ctx context.Context, uid string) (*types.DynamicModel, error)
	UpdateModel(ctx context.Context, uid string, updates map[string]interface{}) error
	DeleteModel(ctx context.Context, uid string) error

	// 属性 CRUD
	CreateAttribute(ctx context.Context, attr *types.DynamicAttribute) error
	ListAttributes(ctx context.Context, modelUID string) ([]types.DynamicAttribute, error)
	UpdateAttribute(ctx context.Context, modelUID, fieldUID string, updates map[string]interface{}) error
	DeleteAttribute(ctx context.Context, modelUID, fieldUID string) error
}

// InstanceService 管理动态模型实例的增删改查与视图。
type InstanceService interface {
	UpsertInstance(ctx context.Context, modelUID string, resourceID *uint64, data map[string]interface{}, auditCtx *AuditContext) (uint64, error)
	UpsertInstanceWithMainline(ctx context.Context, modelUID string, resourceID *uint64, data map[string]interface{}, businessID *uint64, mainlineParentRefID *string, auditCtx *AuditContext) (uint64, error)
	GetInstance(ctx context.Context, resourceID uint64) (*types.Resource, error)
	ListInstances(ctx context.Context, modelUID string, filters map[string]interface{}, page, pageSize int) ([]types.Resource, int64, error)
	DeleteInstance(ctx context.Context, resourceID uint64, auditCtx *AuditContext) error
	GetInstanceView(ctx context.Context, modelUID string, resourceID uint64) (*types.DynamicModelInstanceView, error)
	GetResourceHistoryView(ctx context.Context, modelUID string, resourceID uint64, page, pageSize int) ([]types.ResourceHistoryView, int64, error)
}

// RelationService 管理实例关联、关联类型与模型间关联定义。
type RelationService interface {
	// 关联操作
	CreateRelation(ctx context.Context, sourceID, targetID uint64, associationUID string) error
	DeleteRelation(ctx context.Context, relationID uint64) error
	ListInstanceRelations(ctx context.Context, modelUID string, resourceID uint64, direction, associationUID string) ([]types.InstanceRelationView, error)
	GetTopology(ctx context.Context, startID uint64, maxDepth int, associationUIDs []string, reverse bool) ([]types.TopologyNode, error)
	GetTopologyGraph(ctx context.Context, modelUID string, startID uint64, maxDepth int, associationUIDs []string, reverse bool) (*types.InstanceTopologyGraph, error)

	// 关联类型管理
	ListAssociationTypes(ctx context.Context) ([]types.AssociationType, error)
	GetAssociationType(ctx context.Context, uid string) (*types.AssociationType, error)
	CreateAssociationType(ctx context.Context, item *types.AssociationType) error
	UpdateAssociationType(ctx context.Context, uid string, updates map[string]interface{}) (*types.AssociationType, error)
	DeleteAssociationType(ctx context.Context, uid string) error
	ListModelAssociations(ctx context.Context, sourceModelUID string) ([]types.DynamicModelAssociation, error)
	CreateModelAssociation(ctx context.Context, item *types.DynamicModelAssociation) error
	UpdateModelAssociation(ctx context.Context, sourceModelUID string, id uint64, updates map[string]interface{}) (*types.DynamicModelAssociation, error)
	DeleteModelAssociation(ctx context.Context, sourceModelUID string, id uint64) error
	GetAvailableRelations(ctx context.Context, sourceModelUID string) (map[string]interface{}, error)
}

// UniqueRuleService 管理唯一校验规则与其底层索引同步。
type UniqueRuleService interface {
	EnsureLegacyUniqueRules(ctx context.Context, modelUID string) error
	ListUniqueRules(ctx context.Context, modelUID string) ([]types.UniqueRuleDetail, error)
	CreateUniqueRule(ctx context.Context, rule *types.ModelUniqueRule, fields []string) (*types.UniqueRuleDetail, error)
	UpdateUniqueRule(ctx context.Context, modelUID string, ruleID uint64, updates *types.ModelUniqueRule, fields []string) (*types.UniqueRuleDetail, error)
	DeleteUniqueRule(ctx context.Context, modelUID string, ruleID uint64) error
	ValidateUnique(ctx context.Context, modelUID string, resourceID *uint64, data map[string]interface{}) ([]types.UniqueRuleViolation, error)
	SyncUniqueIndexes(ctx context.Context) error
}

// Service 动态模型服务接口：组合上面按域拆分的 5 个小接口，保持向后兼容
// （现有调用方依赖整个 Service 不受影响；新调用方可按需只依赖所需窄接口）。
// 单个 service 实现满足全部小接口。
type Service interface {
	ModelSchemaService
	InstanceService
	RelationService
	UniqueRuleService
	GraphEventsDriftService
}

// service 动态模型服务实现
type service struct {
	db         *gorm.DB
	attrCache  *AttributeCache
	modelCache *ModelCache
}

// NewService 创建服务实例
func NewService(db *gorm.DB) Service {
	return &service{
		db:         db,
		attrCache:  NewAttributeCache(db),
		modelCache: NewModelCache(db),
	}
}

// isValidFieldName 校验字段名是否安全（防止 SQL 注入）
// 只允许字母、数字、下划线，且不以数字开头，长度限制 1-64
func isValidFieldName(field string) bool {
	if len(field) == 0 || len(field) > 64 {
		return false
	}
	for i, c := range field {
		// 首字符不能是数字
		if i == 0 && (c >= '0' && c <= '9') {
			return false
		}
		// 只允许字母、数字、下划线
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_') {
			return false
		}
	}
	return true
}

// AttributeCache 属性定义缓存
type AttributeCache struct {
	sync.RWMutex
	db    *gorm.DB
	cache map[string][]types.DynamicAttribute // modelUID -> attributes
}

func NewAttributeCache(db *gorm.DB) *AttributeCache {
	return &AttributeCache{
		db:    db,
		cache: make(map[string][]types.DynamicAttribute),
	}
}

// Get 获取模型的属性定义（带缓存）
func (c *AttributeCache) Get(modelUID string) ([]types.DynamicAttribute, error) {
	c.RLock()
	attrs, exists := c.cache[modelUID]
	c.RUnlock()

	if exists {
		return attrs, nil
	}

	// 从数据库加载
	var attributes []types.DynamicAttribute
	if err := c.db.Where("model_uid = ?", modelUID).Order("sort_order ASC, id ASC").Find(&attributes).Error; err != nil {
		return nil, err
	}

	// 写入缓存
	c.Lock()
	c.cache[modelUID] = attributes
	c.Unlock()

	return attributes, nil
}

// Invalidate 使缓存失效
func (c *AttributeCache) Invalidate(modelUID string) {
	c.Lock()
	delete(c.cache, modelUID)
	c.Unlock()
}

// ModelCache 模型定义缓存
type ModelCache struct {
	sync.RWMutex
	db    *gorm.DB
	cache map[string]*types.DynamicModel // modelUID -> Model
}

func NewModelCache(db *gorm.DB) *ModelCache {
	return &ModelCache{
		db:    db,
		cache: make(map[string]*types.DynamicModel),
	}
}

func (c *ModelCache) Get(modelUID string) (*types.DynamicModel, error) {
	c.RLock()
	model, exists := c.cache[modelUID]
	c.RUnlock()

	if exists {
		return model, nil
	}

	var m types.DynamicModel
	query := c.db.Table("dynamic_models")
	if c.db.Migrator().HasTable("model_groups") {
		query = query.
			Select("dynamic_models.*, model_groups.name AS group_name, model_groups.display_name AS group_display_name").
			Joins("LEFT JOIN model_groups ON model_groups.id = dynamic_models.group_id")
	}
	if err := query.Where("dynamic_models.uid = ?", modelUID).First(&m).Error; err != nil {
		return nil, err
	}

	c.Lock()
	c.cache[modelUID] = &m
	c.Unlock()

	return &m, nil
}

// AuditContext 审计上下文
type AuditContext struct {
	UserID    string
	ClientIP  string
	UserAgent string
}

// UpsertInstance 智能写入/更新资源实例
// 自动分流配置数据和状态数据，支持审计日志
func (s *service) UpsertInstance(ctx context.Context, modelUID string, resourceID *uint64, data map[string]interface{}, auditCtx *AuditContext) (uint64, error) {
	return s.UpsertInstanceWithMainline(ctx, modelUID, resourceID, data, nil, nil, auditCtx)
}

// UpsertInstanceWithMainline 写入/更新资源实例，并在模型为主线模型时同事务同步 mainline_instances。
func (s *service) UpsertInstanceWithMainline(
	ctx context.Context,
	modelUID string,
	resourceID *uint64,
	data map[string]interface{},
	businessID *uint64,
	mainlineParentRefID *string,
	auditCtx *AuditContext,
) (uint64, error) {
	scope := auth.EffectiveScope(ctx)

	// 0. 解析并校验目标业务写权限（ADR-5）：带 business_id 的实例仅允许写入已授权业务
	dataBizID := parseBusinessID(data["business_id"])
	var effectiveBizID uint64
	if businessID != nil && *businessID != 0 {
		if dataBizID != 0 && dataBizID != *businessID {
			return 0, fmt.Errorf("business_id mismatch between request (%d) and data (%d)", *businessID, dataBizID)
		}
		effectiveBizID = *businessID
	} else if dataBizID != 0 {
		effectiveBizID = dataBizID
	}
	if effectiveBizID != 0 && !scope.CanWriteBusiness(effectiveBizID) {
		return 0, apperrors.Wrap(apperrors.ErrForbidden, "FORBIDDEN", "no write access to business")
	}

	// 1. 检查模型是否存在
	model, err := s.modelCache.Get(modelUID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return 0, NewModelNotFoundError(modelUID)
		}
		return 0, err
	}

	if model.IsPaused {
		return 0, fmt.Errorf("模型 %s 已停用", modelUID)
	}

	if model.IsMainline && model.MainlineParentUID != nil && strings.TrimSpace(*model.MainlineParentUID) != "" {
		if mainlineParentRefID == nil || strings.TrimSpace(*mainlineParentRefID) == "" {
			return 0, fmt.Errorf("mainline_parent_ref_id is required for model %q", model.UID)
		}
		if effectiveBizID == 0 {
			if parent, parentErr := mainline.NewService(s.db).GetNodeByRef(
				ctx,
				types.TopologyNodeType(strings.TrimSpace(*model.MainlineParentUID)),
				strings.TrimSpace(*mainlineParentRefID),
			); parentErr == nil && parent != nil && parent.BusinessID != 0 {
				effectiveBizID = parent.BusinessID
				if !scope.CanWriteBusiness(effectiveBizID) {
					return 0, apperrors.Wrap(apperrors.ErrForbidden, "FORBIDDEN", "no write access to business")
				}
			}
		}
	}
	if !model.IsMainline && mainlineParentRefID != nil && strings.TrimSpace(*mainlineParentRefID) != "" {
		return 0, fmt.Errorf("mainline_parent_ref_id is only supported for mainline models")
	}

	// 2. 获取属性定义
	attributes, err := s.attrCache.Get(modelUID)
	if err != nil {
		return 0, err
	}

	// 3. 校验数据
	validator := NewValidator(attributes)
	validatedData, err := validator.ValidateData(data)
	if err != nil {
		return 0, err
	}

	// 4. 分流数据：config（主表） vs state（侧车表）
	configData, stateData := SplitDataByCategory(validatedData, attributes)
	if effectiveBizID != 0 {
		if _, exists := configData["business_id"]; !exists {
			configData["business_id"] = effectiveBizID
		}
	}

	violations, err := s.ValidateUnique(ctx, modelUID, resourceID, configData)
	if err != nil {
		return 0, err
	}
	if len(violations) > 0 {
		duplicateErr := NewDuplicateError(modelUID, violations[0].Fields, violations[0].ConflictValues)
		duplicateErr.Details["violations"] = violations
		return 0, duplicateErr
	}

	// 5. 事务写入
	var persistedResourceID uint64
	err = s.db.Transaction(func(tx *gorm.DB) error {
		resource := &types.Resource{
			ModelUID: modelUID,
			Name:     getResourceName(configData),
			Configs:  marshalJSON(configData),
		}

		actor := actorFromContext(ctx, "")
		if auditCtx != nil && strings.TrimSpace(auditCtx.UserID) != "" {
			actor = auditCtx.UserID
		}

		isUpdate := resourceID != nil
		var finalBizID uint64 = effectiveBizID
		if resourceID != nil {
			var existingResource types.Resource
			if err := tx.First(&existingResource, *resourceID).Error; err != nil {
				if err == gorm.ErrRecordNotFound {
					return NewResourceNotFoundError(*resourceID)
				}
				return err
			}
			if existingResource.ModelUID != modelUID {
				return fmt.Errorf("resource %d does not belong to model %s", *resourceID, modelUID)
			}
			existingBizID, bizErr := s.resolveResourceBusinessID(ctx, tx, &existingResource)
			if bizErr != nil {
				return bizErr
			}
			if existingBizID != 0 && !scope.CanWriteBusiness(existingBizID) {
				return apperrors.Wrap(apperrors.ErrForbidden, "FORBIDDEN", "no write access to business resource")
			}
			if effectiveBizID == 0 && existingBizID != 0 {
				finalBizID = existingBizID
				configData["business_id"] = existingBizID
				resource.Configs = marshalJSON(configData)
			}
			resource.ID = existingResource.ID
			resource.ExternalKey = existingResource.ExternalKey
			if auditCtx != nil {
				if err := s.recordHistory(tx, existingResource.ID, modelUID, "update", resource.Name, existingResource.Configs, resource.Configs, auditCtx); err != nil {
					return err
				}
			}
			if err := tx.Model(&types.Resource{}).Where("id = ?", resource.ID).Updates(map[string]interface{}{
				"name":       resource.Name,
				"configs":    resource.Configs,
				"updated_at": time.Now(),
			}).Error; err != nil {
				return ParseDBError(err, modelUID)
			}
		} else {
			if rawKey, ok := data["external_key"].(string); ok && strings.TrimSpace(rawKey) != "" {
				trimmedKey := strings.TrimSpace(rawKey)
				resource.ExternalKey = &trimmedKey
			}
			createTx := tx
			if !tx.Migrator().HasColumn(&types.Resource{}, "external_key") {
				createTx = tx.Omit("external_key")
			}
			if err := createTx.Create(resource).Error; err != nil {
				return ParseDBError(err, modelUID)
			}
			if auditCtx != nil {
				if err := s.recordHistory(tx, resource.ID, modelUID, "create", resource.Name, nil, resource.Configs, auditCtx); err != nil {
					return err
				}
			}
		}

		persistedResourceID = resource.ID

		// 5.2 主线模型实例同步 mainline_instances（同一事务）
		if model.IsMainline {
			syncBizID := businessID
			if syncBizID == nil && finalBizID != 0 {
				v := finalBizID
				syncBizID = &v
			}
			if _, err := mainline.NewService(tx).SyncResourceInstance(ctx, model, resource, syncBizID, mainlineParentRefID); err != nil {
				return err
			}
		}

		// 5.3 Upsert resource_states 表（如果有状态数据）
		if len(stateData) > 0 {
			state := &types.ResourceState{
				ResourceID:    persistedResourceID,
				LastCheckTime: time.Now(),
				HealthStatus:  0, // 默认健康
				Metrics:       marshalJSON(stateData),
			}

			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "resource_id"}},
				DoUpdates: clause.AssignmentColumns([]string{"last_check_time", "metrics", "updated_at"}),
			}).Create(state).Error; err != nil {
				return err
			}
		}

		// 5.4 P3：发出领域事件，并在期望配置更新后自动与已有观测状态重新对账
		evtType := types.EventResourceCreated
		evtSummary := fmt.Sprintf("创建资源 %s(%s)", resource.Name, modelUID)
		if isUpdate {
			evtType = types.EventResourceUpdated
			evtSummary = fmt.Sprintf("更新资源 %s(%s)", resource.Name, modelUID)
		}
		if err := s.emitEvent(tx, evtType, modelUID, persistedResourceID, finalBizID, actor, evtSummary, map[string]interface{}{
			"name": resource.Name,
		}); err != nil {
			return err
		}
		if isUpdate && tx.Migrator().HasColumn(&types.ResourceState{}, "observed_configs") {
			var existingState types.ResourceState
			if err := tx.Where("resource_id = ?", persistedResourceID).First(&existingState).Error; err == nil {
				if observed := decodeJSONObject(existingState.ObservedConfigs); len(observed) > 0 {
					if _, _, _, recErr := s.reconcileStateTx(
						tx, resource, finalBizID, configData, observed, nil, nil, existingState.ReportedBy, actor,
					); recErr != nil {
						return recErr
					}
				}
			}
		}

		return nil
	})

	if err != nil {
		return 0, err
	}

	return persistedResourceID, nil
}

// findExistingResource 根据唯一键查找已存在的资源
func (s *service) findExistingResource(tx *gorm.DB, modelUID string, configData map[string]interface{}, model *types.DynamicModel) (*types.Resource, error) {
	// 解析唯一键配置
	var uniqueConfig types.UniqueFieldConfig
	if model.UniqueFields != nil {
		if err := json.Unmarshal(model.UniqueFields, &uniqueConfig); err != nil {
			return nil, err
		}
	}

	if len(uniqueConfig.Fields) == 0 {
		// 没有唯一键，无法判断是否重复
		return nil, gorm.ErrRecordNotFound
	}

	// 构建查询条件
	query := tx.Model(&types.Resource{}).Where("model_uid = ?", modelUID)
	for _, field := range uniqueConfig.Fields {
		// SQL 注入防护：校验字段名
		if !isValidFieldName(field) {
			return nil, fmt.Errorf("invalid field name in unique config: %s", field)
		}
		value, exists := configData[field]
		if !exists {
			// 唯一键字段缺失，无法查询
			return nil, gorm.ErrRecordNotFound
		}
		// 使用 JSONB 查询
		query = query.Where(fmt.Sprintf("configs->>'%s' = ?", field), fmt.Sprint(value))
	}

	var resource types.Resource
	if err := query.First(&resource).Error; err != nil {
		return nil, err
	}

	return &resource, nil
}

// getResourceName 从配置数据中提取资源名称
func getResourceName(configData map[string]interface{}) string {
	// 优先使用 name 字段
	if name, ok := configData["name"].(string); ok && name != "" {
		return name
	}

	// 其次使用 hostname
	if hostname, ok := configData["hostname"].(string); ok && hostname != "" {
		return hostname
	}

	// 使用 inner_ip
	if ip, ok := configData["inner_ip"].(string); ok && ip != "" {
		return ip
	}

	return "未命名资源"
}

// recordHistory 记录审计日志
// resourceName 为变更当时的资源名称；业务名从变更快照中的 business_id 解析。
// 两者作为冗余快照落库，使审计记录自包含，查询时无需 join 活表。
func (s *service) recordHistory(tx *gorm.DB, resourceID uint64, modelUID, changeType, resourceName string, beforeData, afterData datatypes.JSON, auditCtx *AuditContext) error {
	// 业务归属取变更快照：update/create 用 afterData，delete 用 beforeData。
	snapshot := afterData
	if len(snapshot) == 0 {
		snapshot = beforeData
	}

	history := &types.ResourceHistory{
		ResourceID:   resourceID,
		ModelUID:     modelUID,
		ChangeType:   changeType,
		BeforeData:   beforeData,
		AfterData:    afterData,
		ChangedAt:    time.Now(),
		ResourceName: resourceName,
		BizName:      s.resolveBizName(tx, snapshot),
	}

	if auditCtx != nil {
		history.ChangedBy = auditCtx.UserID
		history.ClientIP = auditCtx.ClientIP
		history.UserAgent = auditCtx.UserAgent
	}

	return tx.Create(history).Error
}

// resolveBizName 从配置快照中解析 business_id，并查出业务名称。
// 无 business_id 或业务不存在时返回空串（多数非主机资源即如此）。
func (s *service) resolveBizName(tx *gorm.DB, configs datatypes.JSON) string {
	if len(configs) == 0 {
		return ""
	}
	var m map[string]interface{}
	if err := json.Unmarshal(configs, &m); err != nil {
		return ""
	}
	bizID := parseBusinessID(m["business_id"])
	if bizID == 0 {
		return ""
	}
	var name string
	tx.Table("businesses").
		Select("name").
		Where("id = ? AND deleted_at IS NULL", bizID).
		Limit(1).
		Scan(&name)
	return name
}

// parseBusinessID 兼容 JSONB 与 Go 值中 business_id 的多种类型（数字 / 字符串）。
func parseBusinessID(v interface{}) uint64 {
	switch bv := v.(type) {
	case uint64:
		return bv
	case int:
		if bv > 0 {
			return uint64(bv)
		}
	case int64:
		if bv > 0 {
			return uint64(bv)
		}
	case float64:
		if bv > 0 {
			return uint64(bv)
		}
	case json.Number:
		if n, err := bv.Int64(); err == nil && n > 0 {
			return uint64(n)
		}
	case string:
		var n uint64
		if _, err := fmt.Sscanf(bv, "%d", &n); err == nil {
			return n
		}
	}
	return 0
}

func businessIDFromConfigs(configs datatypes.JSON) uint64 {
	if len(configs) == 0 {
		return 0
	}
	var m map[string]interface{}
	if err := json.Unmarshal(configs, &m); err != nil {
		return 0
	}
	return parseBusinessID(m["business_id"])
}

func (s *service) resolveResourceBusinessID(ctx context.Context, db *gorm.DB, res *types.Resource) (uint64, error) {
	if res == nil {
		return 0, nil
	}
	if bizID := businessIDFromConfigs(res.Configs); bizID != 0 {
		return bizID, nil
	}
	if db == nil || !db.Migrator().HasTable("mainline_instances") {
		return 0, nil
	}
	var bizID uint64
	if err := db.WithContext(ctx).
		Table("mainline_instances").
		Select("business_id").
		Where("model_name = ? AND ref_id = ? AND deleted_at IS NULL", res.ModelUID, strconv.FormatUint(res.ID, 10)).
		Limit(1).
		Scan(&bizID).Error; err != nil {
		return 0, err
	}
	return bizID, nil
}

func (s *service) resolveResourceBusinessIDs(ctx context.Context, resources []types.Resource) (map[uint64]uint64, error) {
	result := make(map[uint64]uint64, len(resources))
	var unresolvedRefs []string
	refToID := make(map[string][]uint64)
	for i := range resources {
		r := &resources[i]
		if bizID := businessIDFromConfigs(r.Configs); bizID != 0 {
			result[r.ID] = bizID
			continue
		}
		ref := strconv.FormatUint(r.ID, 10)
		unresolvedRefs = append(unresolvedRefs, ref)
		refToID[r.ModelUID+":"+ref] = append(refToID[r.ModelUID+":"+ref], r.ID)
	}
	if len(unresolvedRefs) == 0 || !s.db.Migrator().HasTable("mainline_instances") {
		return result, nil
	}
	var rows []struct {
		ModelName  string
		RefID      string
		BusinessID uint64
	}
	if err := s.db.WithContext(ctx).
		Table("mainline_instances").
		Select("model_name, ref_id, business_id").
		Where("ref_id IN ? AND deleted_at IS NULL", unresolvedRefs).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.BusinessID == 0 {
			continue
		}
		for _, id := range refToID[row.ModelName+":"+row.RefID] {
			result[id] = row.BusinessID
		}
	}
	return result, nil
}

// GetInstance 获取资源实例（含状态数据）
func (s *service) GetInstance(ctx context.Context, resourceID uint64) (*types.Resource, error) {
	var resource types.Resource
	if err := s.db.WithContext(ctx).Preload("State").First(&resource, resourceID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, NewResourceNotFoundError(resourceID)
		}
		return nil, err
	}
	if scope := auth.EffectiveScope(ctx); !scope.IsUnrestricted() {
		bizID, err := s.resolveResourceBusinessID(ctx, s.db, &resource)
		if err != nil {
			return nil, err
		}
		if bizID != 0 && !scope.CanReadBusiness(bizID) {
			return nil, apperrors.Wrap(apperrors.ErrForbidden, "FORBIDDEN", "no access to business resource")
		}
	}

	return &resource, nil
}

// ListInstances 查询资源实例列表
func (s *service) ListInstances(ctx context.Context, modelUID string, filters map[string]interface{}, page, pageSize int) ([]types.Resource, int64, error) {
	scope := auth.EffectiveScope(ctx)
	if !scope.IsUnrestricted() {
		if rawBiz, ok := filters["business_id"]; ok {
			if bizID := parseBusinessID(rawBiz); bizID != 0 && !scope.CanReadBusiness(bizID) {
				return nil, 0, apperrors.Wrap(apperrors.ErrForbidden, "FORBIDDEN", "no access to business")
			}
		}
	}

	query := s.db.WithContext(ctx).Model(&types.Resource{}).Where("model_uid = ?", modelUID)

	// 应用过滤条件（JSONB 查询）
	for key, value := range filters {
		// SQL 注入防护：校验过滤字段名
		if !isValidFieldName(key) {
			return nil, 0, fmt.Errorf("invalid filter key: %s", key)
		}
		query = query.Where(fmt.Sprintf("configs->>'%s' = ?", key), fmt.Sprint(value))
	}

	if scope.IsUnrestricted() {
		// 统计总数
		var total int64
		if err := query.Count(&total).Error; err != nil {
			return nil, 0, err
		}

		// 分页查询
		var resources []types.Resource
		offset := (page - 1) * pageSize
		if err := query.Offset(offset).Limit(pageSize).Order("id DESC").Find(&resources).Error; err != nil {
			return nil, 0, err
		}

		return resources, total, nil
	}

	// 非管理员受业务权限范围约束：过滤掉未授权业务的资源实例（保留无 business_id 的全局模型实例）。
	var all []types.Resource
	if err := query.Order("id DESC").Find(&all).Error; err != nil {
		return nil, 0, err
	}
	bizMap, err := s.resolveResourceBusinessIDs(ctx, all)
	if err != nil {
		return nil, 0, err
	}
	filtered := make([]types.Resource, 0, len(all))
	for _, r := range all {
		bizID := bizMap[r.ID]
		if bizID == 0 || scope.CanReadBusiness(bizID) {
			filtered = append(filtered, r)
		}
	}
	total := int64(len(filtered))
	offset := (page - 1) * pageSize
	if offset >= len(filtered) {
		return []types.Resource{}, total, nil
	}
	end := offset + pageSize
	if end > len(filtered) {
		end = len(filtered)
	}
	return filtered[offset:end], total, nil
}

// DeleteInstance 删除资源实例（软删除）
func (s *service) DeleteInstance(ctx context.Context, resourceID uint64, auditCtx *AuditContext) error {
	var resource types.Resource
	if err := s.db.WithContext(ctx).First(&resource, resourceID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return NewResourceNotFoundError(resourceID)
		}
		return err
	}
	bizID, err := s.resolveResourceBusinessID(ctx, s.db, &resource)
	if err != nil {
		return err
	}
	if scope := auth.EffectiveScope(ctx); !scope.IsUnrestricted() {
		if bizID != 0 && !scope.CanWriteBusiness(bizID) {
			return apperrors.Wrap(apperrors.ErrForbidden, "FORBIDDEN", "no write access to business resource")
		}
	}
	actor := actorFromContext(ctx, "")
	if auditCtx != nil && strings.TrimSpace(auditCtx.UserID) != "" {
		actor = auditCtx.UserID
	}

	return s.db.Transaction(func(tx *gorm.DB) error {
		// 记录审计日志
		if auditCtx != nil {
			if err := s.recordHistory(tx, resourceID, resource.ModelUID, "delete", resource.Name, resource.Configs, nil, auditCtx); err != nil {
				return err
			}
		}

		// 软删除
		if err := tx.Delete(&resource).Error; err != nil {
			return err
		}

		return s.emitEvent(tx, types.EventResourceDeleted, resource.ModelUID, resourceID, bizID, actor,
			fmt.Sprintf("删除资源 %s(%s)", resource.Name, resource.ModelUID),
			map[string]interface{}{"name": resource.Name},
		)
	})
}

// CreateRelation 创建关联关系（按 (source_id, target_id, association_uid) 幂等去重，同事务落库事件）
func (s *service) CreateRelation(ctx context.Context, sourceID, targetID uint64, associationUID string) error {
	if sourceID == targetID {
		return fmt.Errorf("cannot create self-referencing relation on resource %d", sourceID)
	}

	// 1. 查询源和目标资源
	var source, target types.Resource
	if err := s.db.WithContext(ctx).First(&source, sourceID).Error; err != nil {
		return NewResourceNotFoundError(sourceID)
	}
	if err := s.db.WithContext(ctx).First(&target, targetID).Error; err != nil {
		return NewResourceNotFoundError(targetID)
	}

	srcBizID, err := s.resolveResourceBusinessID(ctx, s.db, &source)
	if err != nil {
		return err
	}
	tgtBizID, err := s.resolveResourceBusinessID(ctx, s.db, &target)
	if err != nil {
		return err
	}
	if scope := auth.EffectiveScope(ctx); !scope.IsUnrestricted() {
		if srcBizID != 0 && !scope.CanWriteBusiness(srcBizID) {
			return apperrors.Wrap(apperrors.ErrForbidden, "FORBIDDEN", "no write access to business resource")
		}
		if tgtBizID != 0 && !scope.CanWriteBusiness(tgtBizID) {
			return apperrors.Wrap(apperrors.ErrForbidden, "FORBIDDEN", "no write access to business resource")
		}
	}

	// 2. 幂等检查：相同 (source_id, target_id, association_uid) 已存在则直接成功返回，不重复写边与事件
	var existingCount int64
	if err := s.db.WithContext(ctx).Model(&types.Relation{}).
		Where("source_id = ? AND target_id = ? AND association_uid = ?", sourceID, targetID, associationUID).
		Count(&existingCount).Error; err != nil {
		return err
	}
	if existingCount > 0 {
		return nil
	}

	// 3. 检查是否允许这种关联
	var modelAssoc types.DynamicModelAssociation
	err = s.db.WithContext(ctx).Where(`
		source_model_uid = ? AND
		target_model_uid = ? AND
		association_uid = ?`,
		source.ModelUID, target.ModelUID, associationUID,
	).First(&modelAssoc).Error

	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return NewAssociationNotAllowedError(source.ModelUID, target.ModelUID, associationUID)
		}
		return err
	}

	// 4. 检查映射关系约束
	if err := s.checkCardinality(sourceID, targetID, associationUID, modelAssoc.Mapping); err != nil {
		return err
	}

	// 5. 同事务创建关联并发出事件
	eventBizID := srcBizID
	if eventBizID == 0 {
		eventBizID = tgtBizID
	}
	actor := actorFromContext(ctx, "")
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		relation := &types.Relation{
			SourceID:       sourceID,
			TargetID:       targetID,
			AssociationUID: associationUID,
			SourceModelUID: source.ModelUID,
			TargetModelUID: target.ModelUID,
		}
		if err := tx.Create(relation).Error; err != nil {
			return err
		}
		return s.emitEvent(tx, types.EventRelationCreated, source.ModelUID, sourceID, eventBizID, actor,
			fmt.Sprintf("建立关联 %s(%d) -[%s]-> %s(%d)", source.Name, sourceID, associationUID, target.Name, targetID),
			map[string]interface{}{
				"relation_id":      relation.ID,
				"source_id":        sourceID,
				"target_id":        targetID,
				"source_model_uid": source.ModelUID,
				"target_model_uid": target.ModelUID,
				"association_uid":  associationUID,
			},
		)
	})
}

// checkCardinality 检查关联基数约束
func (s *service) checkCardinality(sourceID, targetID uint64, associationUID, mapping string) error {
	switch mapping {
	case "1:1":
		// 检查源是否已有关联
		var count int64
		s.db.Model(&types.Relation{}).Where("source_id = ? AND association_uid = ?", sourceID, associationUID).Count(&count)
		if count > 0 {
			return NewCardinalityViolationError(mapping, associationUID)
		}

		// 检查目标是否已有关联
		s.db.Model(&types.Relation{}).Where("target_id = ? AND association_uid = ?", targetID, associationUID).Count(&count)
		if count > 0 {
			return NewCardinalityViolationError(mapping, associationUID)
		}

	case "1:N":
		// 检查源是否已有关联
		var count int64
		s.db.Model(&types.Relation{}).Where("source_id = ? AND association_uid = ?", sourceID, associationUID).Count(&count)
		if count > 0 {
			return NewCardinalityViolationError(mapping, associationUID)
		}
	}

	return nil
}

// GetTopology 递归查询拓扑关系
// startID: 起始资源 ID
// maxDepth: 最大递归深度
// associationUIDs: 关联类型过滤（nil 表示所有类型）
// reverse: 是否反向查询（查找父节点）
func (s *service) GetTopology(ctx context.Context, startID uint64, maxDepth int, associationUIDs []string, reverse bool) ([]types.TopologyNode, error) {
	if maxDepth <= 0 || maxDepth > 10 {
		maxDepth = 10 // 限制最大深度
	}

	// 构建 WITH RECURSIVE CTE 查询
	sql := s.buildTopologySQL(startID, maxDepth, associationUIDs, reverse)

	var nodes []types.TopologyNode
	if err := s.db.Raw(sql).Scan(&nodes).Error; err != nil {
		return nil, err
	}

	return nodes, nil
}

// buildTopologySQL 构建拓扑查询 SQL
func (s *service) buildTopologySQL(startID uint64, maxDepth int, associationUIDs []string, reverse bool) string {
	sourceCol, targetCol := "source_id", "target_id"
	if reverse {
		sourceCol, targetCol = targetCol, sourceCol
	}

	assocFilter := ""
	if len(associationUIDs) > 0 {
		quotedUIDs := make([]string, len(associationUIDs))
		for i, uid := range associationUIDs {
			quotedUIDs[i] = fmt.Sprintf("'%s'", uid)
		}
		assocFilter = fmt.Sprintf("AND r.association_uid IN (%s)", strings.Join(quotedUIDs, ", "))
	}

	return fmt.Sprintf(`
		WITH RECURSIVE topology AS (
			-- 起始节点
			SELECT
				res.id AS resource_id,
				res.model_uid,
				res.name,
				''::varchar AS association_uid,
				0 AS depth,
				res.id::text AS path
			FROM resources res
			WHERE res.id = %d AND res.deleted_at IS NULL

			UNION ALL

			-- 递归部分
			SELECT
				res.id AS resource_id,
				res.model_uid,
				res.name,
				r.association_uid,
				t.depth + 1 AS depth,
				t.path || '.' || res.id::text AS path
			FROM topology t
			INNER JOIN relations r ON r.%s = t.resource_id
			INNER JOIN resources res ON res.id = r.%s
			WHERE t.depth < %d
			  AND res.deleted_at IS NULL
			  %s
		)
		SELECT * FROM topology
		ORDER BY depth, resource_id
	`, startID, sourceCol, targetCol, maxDepth, assocFilter)
}

// SyncUniqueIndexes 同步唯一索引（启动时调用）
func (s *service) SyncUniqueIndexes(ctx context.Context) error {
	var models []types.DynamicModel
	if err := s.db.Find(&models).Error; err != nil {
		return err
	}

	for _, model := range models {
		if err := s.syncModelUniqueIndex(model); err != nil {
			return fmt.Errorf("同步模型 %s 的唯一索引失败: %w", model.UID, err)
		}
	}

	return nil
}

// syncModelUniqueIndex 同步单个模型的唯一索引
func (s *service) syncModelUniqueIndex(model types.DynamicModel) error {
	// 解析唯一键配置
	var uniqueConfig types.UniqueFieldConfig
	if model.UniqueFields != nil {
		if err := json.Unmarshal(model.UniqueFields, &uniqueConfig); err != nil {
			return err
		}
	}

	if len(uniqueConfig.Fields) == 0 {
		return nil // 没有唯一键
	}

	// 构建索引 SQL
	indexName := uniqueConfig.Name
	if indexName == "" {
		indexName = fmt.Sprintf("idx_unique_%s", model.UID)
	}

	var cols []string
	for _, field := range uniqueConfig.Fields {
		cols = append(cols, fmt.Sprintf("(configs->>'%s')", field))
	}

	sql := fmt.Sprintf(`
		CREATE UNIQUE INDEX IF NOT EXISTS %s
		ON resources (%s)
		WHERE model_uid = '%s' AND deleted_at IS NULL
	`, indexName, strings.Join(cols, ", "), model.UID)

	return s.db.Exec(sql).Error
}

// marshalJSON 辅助函数：将 map 转为 JSONB
func marshalJSON(data map[string]interface{}) datatypes.JSON {
	if data == nil {
		return datatypes.JSON("{}")
	}
	b, _ := json.Marshal(data)
	return datatypes.JSON(b)
}
