package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/openwende/cmdb/server/internal/core/dynamic_model"
	"github.com/openwende/cmdb/server/internal/types"
)

type analyzeImpactIn struct {
	ModelUID        string   `json:"model_uid" jsonschema:"资源所属动态模型 UID（如 database、cache、app）"`
	ResourceID      uint64   `json:"resource_id" jsonschema:"起始资源实例 ID"`
	Direction       string   `json:"direction,omitempty" jsonschema:"遍历方向：downstream（默认，受当前资源影响的上层依赖方）、upstream（当前资源依赖的下层组件）或 both"`
	MaxDepth        int      `json:"max_depth,omitempty" jsonschema:"最大遍历深度，默认 5，最大 10"`
	AssociationUIDs []string `json:"association_uids,omitempty" jsonschema:"仅沿指定关联类型遍历（如 depends_on、runs_on）"`
}

type queryDriftIn struct {
	ModelUID   string `json:"model_uid,omitempty" jsonschema:"按模型 UID 过滤"`
	BusinessID uint64 `json:"business_id,omitempty" jsonschema:"按业务 ID 过滤"`
	Status     string `json:"status,omitempty" jsonschema:"漂移状态：drifted（默认）、in_sync、unknown 或 all"`
	Limit      int    `json:"limit,omitempty" jsonschema:"最多返回条数，默认 20，最大 100"`
}

type queryDriftOut struct {
	Total int64                     `json:"total" jsonschema:"满足条件的资源总数"`
	Items []types.ResourceDriftItem `json:"items"`
}

func registerP3Tools(s *mcp.Server, q *Query) {
	dmSvc := dynamic_model.NewService(q.db)

	mcp.AddTool(s, &mcp.Tool{
		Name: "analyze_resource_impact",
		Description: "基于第一层资源关系图做环路安全的影响分析（自动受当前用户的业务范围约束）。" +
			"用于评估某个数据库、中间件、应用或配置项变更/故障时波及哪些上下游资源，以及其中哪些资源当前已存在配置漂移。",
		Annotations: readOnly("资源影响分析"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in analyzeImpactIn) (*mcp.CallToolResult, *types.ImpactAnalysisResult, error) {
		res, err := dmSvc.AnalyzeImpact(ctx, in.ModelUID, in.ResourceID, in.Direction, in.MaxDepth, in.AssociationUIDs)
		return nil, res, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name: "query_resource_drift",
		Description: "查询期望状态（CMDB 配置）与采集器上报实际状态之间的配置漂移明细（字段级 desired vs actual 差异），" +
			"自动受当前用户的业务权限范围过滤。",
		Annotations: readOnly("配置漂移查询"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in queryDriftIn) (*mcp.CallToolResult, queryDriftOut, error) {
		params := &types.DriftQueryParams{
			ModelUID: in.ModelUID,
			Status:   in.Status,
			Page:     1,
			PageSize: clampLimit(in.Limit),
		}
		if in.BusinessID != 0 {
			b := in.BusinessID
			params.BusinessID = &b
		}
		items, total, err := dmSvc.ListDrift(ctx, params)
		if err != nil {
			return nil, queryDriftOut{}, err
		}
		return nil, queryDriftOut{Total: total, Items: items}, nil
	})
}
