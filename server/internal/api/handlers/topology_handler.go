package handlers

import (
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/openwende/cmdb/server/internal/core/topology"
	"github.com/openwende/cmdb/server/internal/types"
	"github.com/openwende/cmdb/server/pkg/apperrors"
)

// TopologyHandler 业务拓扑处理器
//
// 真相层:业务拓扑读写统一走 topology.Service(写 sets/modules + 双写 mainline_instances,
// 读经 mainline 主线树),节点详情走 topology.AggregateService。v2 projection 已在 P1 退出拓扑路径。
type TopologyHandler struct {
	service   topology.Service
	aggregate *topology.AggregateService
}

// NewTopologyHandler 创建处理器
func NewTopologyHandler(
	service topology.Service,
	aggregate *topology.AggregateService,
) *TopologyHandler {
	return &TopologyHandler{
		service:   service,
		aggregate: aggregate,
	}
}

// ========== 拓扑树 API ==========

// GetTopologyTree 获取拓扑树
// GET /api/v1/topology/tree
func (h *TopologyHandler) GetTopologyTree(c *gin.Context) {
	var req types.GetTopologyTreeRequest

	// 解析参数
	if bizIDStr := c.Query("business_id"); bizIDStr != "" {
		bizID, err := strconv.ParseUint(bizIDStr, 10, 64)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "无效的业务ID"})
			return
		}
		req.BusinessID = &bizID
	}

	req.IncludeHosts = c.Query("include_hosts") == "true"
	req.MaxDepth, _ = strconv.Atoi(c.DefaultQuery("max_depth", "3"))
	req.ExpandNodeID = c.Query("expand_node_id")

	tree, err := h.service.GetTopologyTree(c.Request.Context(), &req)
	if err != nil {
		if apperrors.Is(err, apperrors.ErrForbidden) {
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"data": tree,
	})
}

// GetNodeChildren 获取节点子节点（懒加载）
// GET /api/v1/topology/node-children/:type/:id
func (h *TopologyHandler) GetNodeChildren(c *gin.Context) {
	nodeType := types.TopologyNodeType(c.Param("type"))
	idStr := c.Param("id")

	var nodeID interface{}
	var err error

	switch nodeType {
	case types.NodeTypeBusiness:
		nodeID, err = strconv.ParseUint(idStr, 10, 64)
	case types.NodeTypeSet, types.NodeTypeModule:
		nodeID, err = strconv.ParseUint(idStr, 10, 64)
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的节点类型"})
		return
	}

	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的节点ID"})
		return
	}

	if !h.requireNodeAccess(c, string(nodeType), idStr, false) {
		return
	}

	children, err := h.service.GetNodeChildren(c.Request.Context(), nodeType, nodeID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"data": children,
	})
}

// GetNodeDetail 获取聚合节点详情
// GET /api/v1/topology/nodes/:id
func (h *TopologyHandler) GetNodeDetail(c *gin.Context) {
	detail, err := h.aggregate.GetNodeDetail(c.Request.Context(), c.Param("id"))
	if err != nil {
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "节点不存在"})
		case err.Error() == "invalid node id":
			c.JSON(http.StatusBadRequest, gin.H{"error": "无效的节点ID"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
		return
	}

	if scope := requestScope(c); !scope.IsUnrestricted() {
		if nodeType, refID, parseErr := parseTopologyHostNodeID(c.Param("id")); parseErr == nil {
			if !h.requireNodeAccess(c, nodeType, refID, false) {
				return
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"data": detail,
	})
}

// GetNodeHosts 获取聚合节点下的主机列表
// GET /api/v1/topology/nodes/:id/hosts
func (h *TopologyHandler) GetNodeHosts(c *gin.Context) {
	nodeType, refID, err := parseTopologyHostNodeID(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的节点ID"})
		return
	}
	if !h.requireNodeAccess(c, nodeType, refID, false) {
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	keyword := strings.TrimSpace(c.Query("keyword"))

	rows, total, err := h.service.GetNodeHosts(c.Request.Context(), nodeType, refID, keyword, page, pageSize)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	totalPage := 0
	if total > 0 {
		totalPage = int(math.Ceil(float64(total) / float64(pageSize)))
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"data": types.AggregateTopologyHostsResponse{
			Items: collapseTopologyHostRows(rows),
			Pagination: types.AggregateTopologyPagination{
				Page:      page,
				PageSize:  pageSize,
				Total:     total,
				TotalPage: totalPage,
			},
		},
	})
}

// GetStatistics 获取拓扑统计信息
// GET /api/v1/topology/statistics
func (h *TopologyHandler) GetStatistics(c *gin.Context) {
	var businessID *uint64

	if bizIDStr := c.Query("business_id"); bizIDStr != "" {
		bizID, err := strconv.ParseUint(bizIDStr, 10, 64)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "无效的业务ID"})
			return
		}
		businessID = &bizID
	}

	stats, err := h.service.GetStatistics(c.Request.Context(), businessID)
	if err != nil {
		if apperrors.Is(err, apperrors.ErrForbidden) {
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"data": stats,
	})
}

// ========== 集群（Set）API ==========

// CreateSet 创建集群
// POST /api/v1/topology/sets
func (h *TopologyHandler) CreateSet(c *gin.Context) {
	var req types.CreateSetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if !requireWriteBusiness(c, req.BusinessID) {
		return
	}

	set, err := h.service.CreateSet(c.Request.Context(), &req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"code": 0,
		"data": set,
	})
}

// GetSet 获取集群详情
// GET /api/v1/topology/sets/:id
func (h *TopologyHandler) GetSet(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的集群ID"})
		return
	}

	set, err := h.service.GetSet(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "集群不存在"})
		return
	}
	if !requireReadBusiness(c, set.BusinessID) {
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"data": set,
	})
}

// ListSets 获取业务下的集群列表
// GET /api/v1/topology/sets?business_id=xxx
func (h *TopologyHandler) ListSets(c *gin.Context) {
	businessIDStr := c.Query("business_id")
	if businessIDStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "缺少 business_id 参数"})
		return
	}

	businessID, err := strconv.ParseUint(businessIDStr, 10, 64)
	if err != nil || businessID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的业务ID"})
		return
	}
	if !requireReadBusiness(c, businessID) {
		return
	}

	sets, err := h.service.ListSets(c.Request.Context(), businessID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"data": sets,
	})
}

// UpdateSet 更新集群
// PUT /api/v1/topology/sets/:id
func (h *TopologyHandler) UpdateSet(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的集群ID"})
		return
	}

	var req types.UpdateSetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if !h.requireNodeAccess(c, "set", strconv.FormatUint(id, 10), true) {
		return
	}

	set, err := h.service.UpdateSet(c.Request.Context(), id, &req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"data": set,
	})
}

// DeleteSet 删除集群
// DELETE /api/v1/topology/sets/:id
func (h *TopologyHandler) DeleteSet(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的集群ID"})
		return
	}

	if !h.requireNodeAccess(c, "set", strconv.FormatUint(id, 10), true) {
		return
	}

	if err := h.service.DeleteSet(c.Request.Context(), id); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"data": gin.H{"message": "删除成功"},
	})
}

// MoveSet 移动集群到另一个业务
// POST /api/v1/topology/sets/:id/move
func (h *TopologyHandler) MoveSet(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的集群ID"})
		return
	}

	var req struct {
		TargetBusinessID uint64 `json:"target_business_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if !h.requireNodeAccess(c, "set", strconv.FormatUint(id, 10), true) || !requireWriteBusiness(c, req.TargetBusinessID) {
		return
	}

	if err := h.service.MoveSet(c.Request.Context(), id, req.TargetBusinessID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"data": gin.H{"message": "移动成功"},
	})
}

// ========== 模块（Module）API ==========

// CreateModule 创建模块
// POST /api/v1/topology/modules
func (h *TopologyHandler) CreateModule(c *gin.Context) {
	var req types.CreateModuleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if !h.requireNodeAccess(c, "set", strconv.FormatUint(req.SetID, 10), true) {
		return
	}

	module, err := h.service.CreateModule(c.Request.Context(), &req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"code": 0,
		"data": module,
	})
}

// GetModule 获取模块详情
// GET /api/v1/topology/modules/:id
func (h *TopologyHandler) GetModule(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的模块ID"})
		return
	}
	if !h.requireNodeAccess(c, "module", strconv.FormatUint(id, 10), false) {
		return
	}

	module, err := h.service.GetModule(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "模块不存在"})
		return
	}
	if !requireReadBusiness(c, module.BusinessID) {
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"data": module,
	})
}

// ListModules 获取集群下的模块列表
// GET /api/v1/topology/modules?set_id=xxx
func (h *TopologyHandler) ListModules(c *gin.Context) {
	setIDStr := c.Query("set_id")
	businessIDStr := c.Query("business_id")

	if setIDStr != "" {
		setID, err := strconv.ParseUint(setIDStr, 10, 64)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "无效的集群ID"})
			return
		}
		if !h.requireNodeAccess(c, "set", strconv.FormatUint(setID, 10), false) {
			return
		}

		modules, err := h.service.ListModules(c.Request.Context(), setID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"code": 0,
			"data": modules,
		})
		return
	}

	if businessIDStr != "" {
		businessID, err := strconv.ParseUint(businessIDStr, 10, 64)
		if err != nil || businessID == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "无效的业务ID"})
			return
		}
		if !requireReadBusiness(c, businessID) {
			return
		}

		modules, err := h.service.ListModulesByBusiness(c.Request.Context(), businessID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"code": 0,
			"data": modules,
		})
		return
	}

	c.JSON(http.StatusBadRequest, gin.H{"error": "需要提供 set_id 或 business_id 参数"})
}

// UpdateModule 更新模块
// PUT /api/v1/topology/modules/:id
func (h *TopologyHandler) UpdateModule(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的模块ID"})
		return
	}
	if !h.requireNodeAccess(c, "module", strconv.FormatUint(id, 10), false) {
		return
	}

	var req types.UpdateModuleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if !h.requireNodeAccess(c, "module", strconv.FormatUint(id, 10), true) {
		return
	}

	module, err := h.service.UpdateModule(c.Request.Context(), id, &req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"data": module,
	})
}

// DeleteModule 删除模块
// DELETE /api/v1/topology/modules/:id
func (h *TopologyHandler) DeleteModule(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的模块ID"})
		return
	}
	if !h.requireNodeAccess(c, "module", strconv.FormatUint(id, 10), false) {
		return
	}

	if !h.requireNodeAccess(c, "module", strconv.FormatUint(id, 10), true) {
		return
	}

	if err := h.service.DeleteModule(c.Request.Context(), id); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"data": gin.H{"message": "删除成功"},
	})
}

// MoveModule 移动模块到另一个集群
// POST /api/v1/topology/modules/:id/move
func (h *TopologyHandler) MoveModule(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的模块ID"})
		return
	}
	if !h.requireNodeAccess(c, "module", strconv.FormatUint(id, 10), false) {
		return
	}

	var req struct {
		TargetSetID uint64 `json:"target_set_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if !h.requireNodeAccess(c, "module", strconv.FormatUint(id, 10), true) ||
		!h.requireNodeAccess(c, "set", strconv.FormatUint(req.TargetSetID, 10), true) {
		return
	}

	if err := h.service.MoveModule(c.Request.Context(), id, req.TargetSetID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"data": gin.H{"message": "移动成功"},
	})
}

// ========== 主机转移 API ==========

// TransferHosts 转移主机到目标模块
// POST /api/v1/topology/hosts/transfer
func (h *TopologyHandler) TransferHosts(c *gin.Context) {
	var req types.TransferHostsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if !h.requireNodeAccess(c, "module", strconv.FormatUint(req.TargetModuleID, 10), true) {
		return
	}
	if req.SourceModuleID != nil && *req.SourceModuleID != 0 {
		if !h.requireNodeAccess(c, "module", strconv.FormatUint(*req.SourceModuleID, 10), true) {
			return
		}
	}
	if !h.requireHostsWriteAccess(c, req.HostIDs) {
		return
	}

	result, err := h.service.TransferHosts(c.Request.Context(), &req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"data": result,
	})
}

// TransferHostsToPool 将主机转移到资源池
// POST /api/v1/topology/hosts/transfer-to-pool
func (h *TopologyHandler) TransferHostsToPool(c *gin.Context) {
	var req struct {
		HostIDs []uuid.UUID `json:"host_ids" binding:"required,min=1"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if !requirePoolAccess(c) || !h.requireHostsWriteAccess(c, req.HostIDs) {
		return
	}

	result, err := h.service.TransferHostsToPool(c.Request.Context(), req.HostIDs)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"data": result,
	})
}

// GetModuleHosts 获取模块下的主机列表
// GET /api/v1/topology/modules/:id/hosts
func (h *TopologyHandler) GetModuleHosts(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的模块ID"})
		return
	}
	if !h.requireNodeAccess(c, "module", strconv.FormatUint(id, 10), false) {
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}

	hosts, total, err := h.service.GetModuleHosts(c.Request.Context(), id, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"data": gin.H{
			"items": hosts,
			"pagination": gin.H{
				"page":       page,
				"page_size":  pageSize,
				"total":      total,
				"total_page": (total + int64(pageSize) - 1) / int64(pageSize),
			},
		},
	})
}

func parseTopologyHostNodeID(raw string) (string, string, error) {
	raw = strings.TrimSpace(raw)
	switch {
	case strings.HasPrefix(raw, "idle_set-"):
		return "idle_set", strings.TrimPrefix(raw, "idle_set-"), nil
	case strings.HasPrefix(raw, "idle_module-"):
		return "idle_module", strings.TrimPrefix(raw, "idle_module-"), nil
	}

	idx := strings.Index(raw, "-")
	if idx <= 0 || idx >= len(raw)-1 {
		return "", "", errors.New("invalid node id")
	}

	return raw[:idx], raw[idx+1:], nil
}

func collapseTopologyHostRows(rows []topology.TopologyHostRow) []types.AggregateTopologyHostItem {
	items := make([]types.AggregateTopologyHostItem, 0, len(rows))
	seen := make(map[string]int, len(rows))

	for _, row := range rows {
		if idx, ok := seen[row.HostID]; ok {
			if items[idx].Module == nil && row.ModuleID != nil && row.ModuleName != nil {
				items[idx].Module = &types.AggregateTopologyHostModule{
					ID:   *row.ModuleID,
					Name: *row.ModuleName,
				}
			}
			if items[idx].Set == nil && row.SetID != nil && row.SetName != nil {
				items[idx].Set = &types.AggregateTopologyHostSet{
					ID:   *row.SetID,
					Name: *row.SetName,
				}
			}
			continue
		}

		item := types.AggregateTopologyHostItem{
			HostID:    row.HostID,
			DisplayID: row.DisplayID,
			InnerIPv4: row.InnerIPv4,
			InnerIPv6: row.InnerIPv6,
			Status:    row.Status,
		}
		if row.CloudAreaID != nil && row.CloudAreaName != nil {
			item.CloudArea = &types.AggregateTopologyHostCloudArea{
				ID:   *row.CloudAreaID,
				Name: *row.CloudAreaName,
			}
		}
		if row.ModuleID != nil && row.ModuleName != nil {
			item.Module = &types.AggregateTopologyHostModule{
				ID:   *row.ModuleID,
				Name: *row.ModuleName,
			}
		}
		if row.SetID != nil && row.SetName != nil {
			item.Set = &types.AggregateTopologyHostSet{
				ID:   *row.SetID,
				Name: *row.SetName,
			}
		}

		seen[row.HostID] = len(items)
		items = append(items, item)
	}

	return items
}

// InitializeBusinessTopology 初始化业务拓扑
// POST /api/v1/topology/businesses/:id/initialize
func (h *TopologyHandler) InitializeBusinessTopology(c *gin.Context) {
	businessIDStr := c.Param("id")
	businessID, err := strconv.ParseUint(businessIDStr, 10, 64)
	if err != nil || businessID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的业务ID"})
		return
	}
	if !requireWriteBusiness(c, businessID) {
		return
	}

	if err := h.service.InitializeBusinessTopology(c.Request.Context(), businessID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"data": gin.H{"message": "初始化成功"},
	})
}

func (h *TopologyHandler) requireNodeAccess(c *gin.Context, nodeType, refID string, write bool) bool {
	scope := requestScope(c)
	if scope.IsUnrestricted() {
		return true
	}
	bizID, err := h.service.ResolveNodeBusinessID(c.Request.Context(), nodeType, refID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "节点不存在"})
			return false
		}
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: unable to verify business access"})
		return false
	}
	if write {
		return requireWriteBusiness(c, bizID)
	}
	return requireReadBusiness(c, bizID)
}

func (h *TopologyHandler) requireHostsWriteAccess(c *gin.Context, hostIDs []uuid.UUID) bool {
	scope := requestScope(c)
	if scope.IsUnrestricted() {
		return true
	}
	placements, err := h.service.GetHostPlacements(c.Request.Context(), hostIDs)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return false
	}
	for _, hostID := range hostIDs {
		if !scope.CanWriteHostPlacements(placements[hostID]) {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: no write access to host"})
			return false
		}
	}
	return true
}
