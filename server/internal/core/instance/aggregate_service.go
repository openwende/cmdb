package instance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/openwende/cmdb/server/internal/auth"
	"github.com/openwende/cmdb/server/internal/core/dynamic_model"
	"github.com/openwende/cmdb/server/internal/storage"
	"github.com/openwende/cmdb/server/internal/types"
	"github.com/openwende/cmdb/server/pkg/apperrors"
	"gorm.io/gorm"
)

var ErrInvalidInstanceKey = errors.New("invalid instance key")

type AggregateService struct {
	db           *gorm.DB
	dynamicModel dynamic_model.Service
}

func NewAggregateService(db *gorm.DB, dynamicModelService dynamic_model.Service) *AggregateService {
	if dynamicModelService == nil && db != nil {
		dynamicModelService = dynamic_model.NewService(db)
	}
	return &AggregateService{
		db:           db,
		dynamicModel: dynamicModelService,
	}
}

// InstanceStatistics 按模型类型聚合实例数量，供运营概览"实例统计"分布图（R4）。
// 与概览实例口径一致：mainline 实例(set/module，排除 business) + 动态模型实例(resources)，
// 按模型显示名(dynamic_models.name，回退 uid)分组。
func (s *AggregateService) InstanceStatistics(ctx context.Context) (*types.InstanceStatistics, error) {
	out := &types.InstanceStatistics{ByModel: []types.HostStatBucket{}}
	scope := auth.EffectiveScope(ctx)
	if scope.IsUnrestricted() {
		const sql = `
			SELECT COALESCE(NULLIF(m.name, ''), sub.uid) AS name, sub.cnt AS count
			FROM (
				SELECT model_name AS uid, COUNT(*) AS cnt
				FROM mainline_instances
				WHERE deleted_at IS NULL AND model_name <> 'business'
				GROUP BY model_name
				UNION ALL
				SELECT model_uid AS uid, COUNT(*) AS cnt
				FROM resources
				WHERE deleted_at IS NULL
				GROUP BY model_uid
			) sub
			LEFT JOIN dynamic_models m ON m.uid = sub.uid
			ORDER BY count DESC`
		if err := s.db.WithContext(ctx).Raw(sql).Scan(&out.ByModel).Error; err != nil {
			return nil, err
		}
	} else {
		allowed := scope.AllowedBusinessIDs()
		if len(allowed) == 0 {
			const sql = `
				SELECT COALESCE(NULLIF(m.name, ''), sub.uid) AS name, sub.cnt AS count
				FROM (
					SELECT model_uid AS uid, COUNT(*) AS cnt
					FROM resources
					WHERE deleted_at IS NULL AND business_id IS NULL
					GROUP BY model_uid
				) sub
				LEFT JOIN dynamic_models m ON m.uid = sub.uid
				ORDER BY count DESC`
			if err := s.db.WithContext(ctx).Raw(sql).Scan(&out.ByModel).Error; err != nil {
				return nil, err
			}
		} else {
			const sql = `
				SELECT COALESCE(NULLIF(m.name, ''), sub.uid) AS name, sub.cnt AS count
				FROM (
					SELECT model_name AS uid, COUNT(*) AS cnt
					FROM mainline_instances
					WHERE deleted_at IS NULL AND model_name <> 'business' AND business_id IN ?
					GROUP BY model_name
					UNION ALL
					SELECT model_uid AS uid, COUNT(*) AS cnt
					FROM resources
					WHERE deleted_at IS NULL AND (business_id IS NULL OR business_id IN ?)
					GROUP BY model_uid
				) sub
				LEFT JOIN dynamic_models m ON m.uid = sub.uid
				ORDER BY count DESC`
			if err := s.db.WithContext(ctx).Raw(sql, allowed, allowed).Scan(&out.ByModel).Error; err != nil {
				return nil, err
			}
		}
	}
	if out.ByModel == nil {
		out.ByModel = []types.HostStatBucket{}
	}
	return out, nil
}

func (s *AggregateService) GetAggregateInstance(ctx context.Context, instanceKey string) (*types.AggregateInstanceView, error) {
	modelUID, rawID, err := parseAggregateInstanceKey(instanceKey)
	if err != nil {
		return nil, err
	}

	switch modelUID {
	case "business", "set", "module":
		return s.getMainlineAggregateInstance(ctx, modelUID, rawID)
	case "host":
		return s.getHostAggregateInstance(ctx, rawID)
	default:
		resourceID, err := strconv.ParseUint(rawID, 10, 64)
		if err != nil {
			return nil, ErrInvalidInstanceKey
		}
		return s.getResourceAggregateInstance(ctx, modelUID, resourceID)
	}
}

func (s *AggregateService) getResourceAggregateInstance(ctx context.Context, modelUID string, resourceID uint64) (*types.AggregateInstanceView, error) {
	detail, err := s.dynamicModel.GetInstanceView(ctx, modelUID, resourceID)
	if err != nil {
		return nil, err
	}

	relations, err := s.dynamicModel.ListInstanceRelations(ctx, modelUID, resourceID, "both", "")
	if err != nil {
		return nil, err
	}

	historyItems, historyTotal, err := s.dynamicModel.GetResourceHistoryView(ctx, modelUID, resourceID, 1, 10)
	if err != nil {
		return nil, err
	}

	instanceKey := fmt.Sprintf("%s:%d", modelUID, resourceID)

	return &types.AggregateInstanceView{
		InstanceKey: instanceKey,
		Model: types.AggregateInstanceModelSummary{
			ModelUID:    detail.ModelUID,
			DisplayName: detail.Name,
		},
		Properties: detail.Configs,
		BindingContext: map[string]any{
			"instance_key":   instanceKey,
			"model_uid":      modelUID,
			"resource_id":    resourceID,
			"topology_bound": false,
		},
		RelationSummary: map[string]any{
			"total": relationsCount(relations),
			"items": relations,
		},
		HistorySummary: map[string]any{
			"total": historyTotal,
			"items": historyItems,
		},
		AllowedActions: allowedActionsForAggregateInstance(modelUID),
	}, nil
}

func (s *AggregateService) ListAggregateInstances(ctx context.Context, modelUID string, page, pageSize int) ([]types.AggregateInstanceView, int64, error) {
	switch modelUID {
	case "business", "set", "module":
		return s.listMainlineAggregateInstances(ctx, modelUID, page, pageSize)
	case "host":
		return s.listHostAggregateInstances(ctx, page, pageSize)
	default:
		return s.listResourceAggregateInstances(ctx, modelUID, page, pageSize)
	}
}

func (s *AggregateService) listResourceAggregateInstances(ctx context.Context, modelUID string, page, pageSize int) ([]types.AggregateInstanceView, int64, error) {
	resources, total, err := s.dynamicModel.ListInstances(ctx, modelUID, map[string]interface{}{}, page, pageSize)
	if err != nil {
		return nil, 0, err
	}

	items := make([]types.AggregateInstanceView, 0, len(resources))
	for _, resource := range resources {
		items = append(items, types.AggregateInstanceView{
			InstanceKey: fmt.Sprintf("%s:%d", resource.ModelUID, resource.ID),
			Model: types.AggregateInstanceModelSummary{
				ModelUID:    resource.ModelUID,
				DisplayName: resource.Name,
			},
			Properties:     decodeInstanceConfigs(resource.Configs),
			BindingContext: map[string]any{"topology_bound": false},
			AllowedActions: allowedActionsForAggregateInstance(resource.ModelUID),
		})
	}

	return items, total, nil
}

func (s *AggregateService) getMainlineAggregateInstance(ctx context.Context, modelUID, refID string) (*types.AggregateInstanceView, error) {
	var node types.MainlineInstance
	if err := s.db.WithContext(ctx).
		Where("model_name = ? AND ref_id = ?", modelUID, strings.TrimSpace(refID)).
		First(&node).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, dynamic_model.NewResourceNotFoundError(0)
		}
		return nil, err
	}
	if !auth.EffectiveScope(ctx).CanReadBusiness(node.BusinessID) {
		return nil, apperrors.Wrap(apperrors.ErrForbidden, "FORBIDDEN", "no access to business")
	}

	properties := map[string]any{
		"name": node.Name,
	}
	for key, value := range decodeInstanceConfigs(node.Extra) {
		properties[key] = value
	}

	return &types.AggregateInstanceView{
		InstanceKey: fmt.Sprintf("%s:%s", modelUID, node.RefID),
		Model: types.AggregateInstanceModelSummary{
			ModelUID:    modelUID,
			DisplayName: node.Name,
		},
		Properties: properties,
		BindingContext: map[string]any{
			"source":         "mainline",
			"topology_bound": true,
			"business_id":    strconv.FormatUint(node.BusinessID, 10),
			"ref_id":         node.RefID,
			"path":           node.Path,
			"level":          node.Level,
		},
		RelationSummary: map[string]any{"total": 0, "items": []any{}},
		HistorySummary:  map[string]any{"total": 0, "items": []any{}},
		AllowedActions:  allowedActionsForAggregateInstance(modelUID),
	}, nil
}

func (s *AggregateService) getHostAggregateInstance(ctx context.Context, hostID string) (*types.AggregateInstanceView, error) {
	parsedHostID, err := uuid.Parse(strings.TrimSpace(hostID))
	if err != nil {
		return nil, ErrInvalidInstanceKey
	}

	var host types.Host
	if err := s.db.WithContext(ctx).Where("id = ?", parsedHostID).First(&host).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, dynamic_model.NewResourceNotFoundError(0)
		}
		return nil, err
	}
	if scope := auth.EffectiveScope(ctx); !scope.IsUnrestricted() {
		placements, placeErr := storage.ListHostPlacements(ctx, s.db, []uuid.UUID{parsedHostID})
		if placeErr != nil {
			return nil, placeErr
		}
		if !scope.CanReadHostPlacements(placements[parsedHostID]) {
			return nil, apperrors.Wrap(apperrors.ErrForbidden, "FORBIDDEN", "no access to host")
		}
	}

	topologyBound, businessIDs, moduleIDs, err := s.loadHostBindingContext(ctx, parsedHostID)
	if err != nil {
		return nil, err
	}

	return &types.AggregateInstanceView{
		InstanceKey: fmt.Sprintf("host:%s", host.ID.String()),
		Model: types.AggregateInstanceModelSummary{
			ModelUID:    "host",
			DisplayName: host.HostName,
		},
		Properties: map[string]any{
			"name":       host.HostName,
			"primary_ip": host.PrimaryIP,
			"status":     host.Status,
		},
		BindingContext: map[string]any{
			"source":         "host",
			"topology_bound": topologyBound,
			"business_ids":   businessIDs,
			"module_ids":     moduleIDs,
		},
		RelationSummary: map[string]any{"total": 0, "items": []any{}},
		HistorySummary:  map[string]any{"total": 0, "items": []any{}},
		AllowedActions:  allowedActionsForAggregateInstance("host"),
	}, nil
}

func (s *AggregateService) listMainlineAggregateInstances(ctx context.Context, modelUID string, page, pageSize int) ([]types.AggregateInstanceView, int64, error) {
	query := s.db.WithContext(ctx).Model(&types.MainlineInstance{}).Where("model_name = ?", modelUID)
	if scope := auth.EffectiveScope(ctx); !scope.IsUnrestricted() {
		allowed := scope.AllowedBusinessIDs()
		if len(allowed) == 0 {
			return []types.AggregateInstanceView{}, 0, nil
		}
		query = query.Where("business_id IN ?", allowed)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var nodes []types.MainlineInstance
	offset := (page - 1) * pageSize
	if err := query.Order("sort_order ASC, id ASC").Offset(offset).Limit(pageSize).Find(&nodes).Error; err != nil {
		return nil, 0, err
	}

	items := make([]types.AggregateInstanceView, 0, len(nodes))
	for _, node := range nodes {
		properties := map[string]any{
			"name": node.Name,
		}
		for key, value := range decodeInstanceConfigs(node.Extra) {
			properties[key] = value
		}

		items = append(items, types.AggregateInstanceView{
			InstanceKey: fmt.Sprintf("%s:%s", modelUID, node.RefID),
			Model: types.AggregateInstanceModelSummary{
				ModelUID:    modelUID,
				DisplayName: node.Name,
			},
			Properties: properties,
			BindingContext: map[string]any{
				"source":         "mainline",
				"topology_bound": true,
				"business_id":    strconv.FormatUint(node.BusinessID, 10),
				"ref_id":         node.RefID,
				"path":           node.Path,
				"level":          node.Level,
			},
			AllowedActions: allowedActionsForAggregateInstance(modelUID),
		})
	}

	return items, total, nil
}

func (s *AggregateService) listHostAggregateInstances(ctx context.Context, page, pageSize int) ([]types.AggregateInstanceView, int64, error) {
	query := s.db.WithContext(ctx).Model(&types.Host{}).Where("deleted_at IS NULL")
	if scope := auth.EffectiveScope(ctx); !scope.IsUnrestricted() {
		allowed := scope.AllowedBusinessIDs()
		if len(allowed) == 0 && !scope.CanAccessPool() {
			return []types.AggregateInstanceView{}, 0, nil
		}
		if scope.CanAccessPool() && len(allowed) > 0 {
			query = query.Where(
				"(EXISTS (SELECT 1 FROM host_node_memberships hnm_s WHERE hnm_s.host_id = hosts.id AND hnm_s.node_kind = ? AND hnm_s.business_id IN ?) OR EXISTS (SELECT 1 FROM host_node_memberships hnm_p WHERE hnm_p.host_id = hosts.id AND hnm_p.node_kind = ?) OR NOT EXISTS (SELECT 1 FROM host_node_memberships hnm_a WHERE hnm_a.host_id = hosts.id))",
				types.NodeKindBizModule, allowed, types.NodeKindPoolDirectory,
			)
		} else if len(allowed) > 0 {
			query = query.Where(
				"EXISTS (SELECT 1 FROM host_node_memberships hnm_s WHERE hnm_s.host_id = hosts.id AND hnm_s.node_kind = ? AND hnm_s.business_id IN ?)",
				types.NodeKindBizModule, allowed,
			)
		} else {
			query = query.Where(
				"(EXISTS (SELECT 1 FROM host_node_memberships hnm_p WHERE hnm_p.host_id = hosts.id AND hnm_p.node_kind = ?) OR NOT EXISTS (SELECT 1 FROM host_node_memberships hnm_a WHERE hnm_a.host_id = hosts.id))",
				types.NodeKindPoolDirectory,
			)
		}
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var hosts []types.Host
	offset := (page - 1) * pageSize
	if err := query.Order("created_at DESC, id DESC").Offset(offset).Limit(pageSize).Find(&hosts).Error; err != nil {
		return nil, 0, err
	}

	items := make([]types.AggregateInstanceView, 0, len(hosts))
	for _, host := range hosts {
		topologyBound, businessIDs, moduleIDs, err := s.loadHostBindingContext(ctx, host.ID)
		if err != nil {
			return nil, 0, err
		}

		items = append(items, types.AggregateInstanceView{
			InstanceKey: fmt.Sprintf("host:%s", host.ID.String()),
			Model: types.AggregateInstanceModelSummary{
				ModelUID:    "host",
				DisplayName: host.HostName,
			},
			Properties: map[string]any{
				"name":       host.HostName,
				"primary_ip": host.PrimaryIP,
				"status":     host.Status,
			},
			BindingContext: map[string]any{
				"source":         "host",
				"topology_bound": topologyBound,
				"business_ids":   businessIDs,
				"module_ids":     moduleIDs,
			},
			AllowedActions: allowedActionsForAggregateInstance("host"),
		})
	}

	return items, total, nil
}

func (s *AggregateService) loadHostBindingContext(ctx context.Context, hostID uuid.UUID) (bool, []string, []uint64, error) {
	type hostBusinessRow struct {
		BusinessID string
	}

	type hostModuleRow struct {
		ModuleID uint64
	}

	// 读切换：业务归属读 host_node_memberships biz_module 的冗余列 business_id。
	// 一主机多模块同业务会出现多行，按业务维度需 DISTINCT 去重。
	var businessRows []hostBusinessRow
	if err := s.db.WithContext(ctx).
		Table("host_node_memberships").
		Select("DISTINCT business_id").
		Where("host_id = ? AND node_kind = ?", hostID.String(), types.NodeKindBizModule).
		Find(&businessRows).Error; err != nil {
		return false, nil, nil, err
	}

	// 读切换：模块归属读 host_node_memberships biz_module 的 node_id（即 module_id）。
	var moduleRows []hostModuleRow
	if err := s.db.WithContext(ctx).
		Table("host_node_memberships").
		Select("node_id AS module_id").
		Where("host_id = ? AND node_kind = ?", hostID.String(), types.NodeKindBizModule).
		Find(&moduleRows).Error; err != nil {
		return false, nil, nil, err
	}

	businessIDs := make([]string, 0, len(businessRows))
	for _, row := range businessRows {
		if row.BusinessID != "" {
			businessIDs = append(businessIDs, row.BusinessID)
		}
	}

	moduleIDs := make([]uint64, 0, len(moduleRows))
	for _, row := range moduleRows {
		if row.ModuleID != 0 {
			moduleIDs = append(moduleIDs, row.ModuleID)
		}
	}

	return len(businessIDs) > 0 || len(moduleIDs) > 0, businessIDs, moduleIDs, nil
}

func parseAggregateInstanceKey(instanceKey string) (string, string, error) {
	parts := strings.SplitN(strings.TrimSpace(instanceKey), ":", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", ErrInvalidInstanceKey
	}

	return parts[0], parts[1], nil
}

func allowedActionsForAggregateInstance(modelUID string) []string {
	actions := []string{"view_relations", "view_history"}
	if modelUID == "host" {
		actions = append(actions, "bind_topology", "unbind_topology")
	}
	return actions
}

func relationsCount(items []types.InstanceRelationView) int {
	return len(items)
}

func decodeInstanceConfigs(raw []byte) map[string]any {
	if len(raw) == 0 {
		return nil
	}

	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil
	}
	return decoded
}
