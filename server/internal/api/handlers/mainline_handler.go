package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/openwende/cmdb/server/internal/core/mainline"
	"github.com/openwende/cmdb/server/internal/core/topology"
	"github.com/openwende/cmdb/server/internal/types"
	"github.com/openwende/cmdb/server/pkg/apperrors"
)

type MainlineHandler struct {
	mainlineService mainline.Service
	topologyService topology.Service
}

func NewMainlineHandler(
	mainlineService mainline.Service,
	topologyService topology.Service,
) *MainlineHandler {
	return &MainlineHandler{
		mainlineService: mainlineService,
		topologyService: topologyService,
	}
}

func (h *MainlineHandler) ListModels(c *gin.Context) {
	models, err := h.mainlineService.ListMainlineModels(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	items := make([]types.MainlineModelResponse, 0, len(models))
	for _, model := range models {
		item := types.MainlineModelResponse{
			UID:               model.UID,
			DisplayName:       model.Name,
			Classification:    model.Classification,
			Icon:              model.Icon,
			Description:       model.Description,
			Scope:             model.MainlineScope,
			Level:             model.MainlineLevel,
			ParentModelUID:    model.MainlineParentUID,
			IsBuiltin:         model.IsBuiltin,
			IsTopologyBuiltin: model.IsTopologyBuiltin,
		}
		items = append(items, item)
	}

	c.JSON(http.StatusOK, gin.H{"code": 0, "data": gin.H{"items": items}})
}

func (h *MainlineHandler) CreateModel(c *gin.Context) {
	var req types.CreateMainlineModelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	model, err := h.mainlineService.CreateMainlineModel(c.Request.Context(), &req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"code": 0, "data": types.MainlineModelResponse{
		UID:               model.UID,
		DisplayName:       model.Name,
		Classification:    model.Classification,
		Icon:              model.Icon,
		Description:       model.Description,
		Scope:             model.MainlineScope,
		Level:             model.MainlineLevel,
		ParentModelUID:    model.MainlineParentUID,
		IsBuiltin:         model.IsBuiltin,
		IsTopologyBuiltin: model.IsTopologyBuiltin,
	}})
}

func (h *MainlineHandler) UpdateModel(c *gin.Context) {
	uid := strings.TrimSpace(c.Param("uid"))
	if uid == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing uid"})
		return
	}
	var req types.UpdateMainlineModelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	model, err := h.mainlineService.UpdateMainlineModel(c.Request.Context(), uid, &req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 0, "data": types.MainlineModelResponse{
		UID:               model.UID,
		DisplayName:       model.Name,
		Classification:    model.Classification,
		Icon:              model.Icon,
		Description:       model.Description,
		Scope:             model.MainlineScope,
		Level:             model.MainlineLevel,
		ParentModelUID:    model.MainlineParentUID,
		IsBuiltin:         model.IsBuiltin,
		IsTopologyBuiltin: model.IsTopologyBuiltin,
	}})
}

func (h *MainlineHandler) GetTree(c *gin.Context) {
	var req types.GetTopologyTreeRequest
	if bizIDStr := c.Query("business_id"); bizIDStr != "" {
		bizID, err := strconv.ParseUint(bizIDStr, 10, 64)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid business_id"})
			return
		}
		req.BusinessID = &bizID
	}
	req.IncludeHosts = c.Query("include_hosts") == "true"
	req.MaxDepth, _ = strconv.Atoi(c.DefaultQuery("max_depth", "10"))
	req.ExpandNodeID = c.Query("expand_node_id")

	tree, err := h.topologyService.GetTopologyTree(c.Request.Context(), &req)
	if err != nil {
		if apperrors.Is(err, apperrors.ErrForbidden) {
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 0, "data": tree})
}

func (h *MainlineHandler) GetTopologySettings(c *gin.Context) {
	settings, err := h.mainlineService.GetTopologySettings(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 0, "data": settings})
}

func (h *MainlineHandler) CreateNode(c *gin.Context) {
	var req types.CreateMainlineNodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.BusinessID != 0 && !requireWriteBusiness(c, req.BusinessID) {
		return
	}
	node, err := h.mainlineService.CreateCustomNode(c.Request.Context(), &req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"code": 0, "data": node})
}

func (h *MainlineHandler) UpdateNode(c *gin.Context) {
	modelUID := strings.TrimSpace(c.Param("model_uid"))
	refID := strings.TrimSpace(c.Param("ref_id"))
	if scope := requestScope(c); !scope.IsUnrestricted() {
		bizID, resolveErr := h.topologyService.ResolveNodeBusinessID(c.Request.Context(), modelUID, refID)
		if resolveErr == nil && !requireWriteBusiness(c, bizID) {
			return
		}
	}
	var req types.UpdateMainlineNodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	node, err := h.mainlineService.UpdateCustomNode(c.Request.Context(), modelUID, refID, &req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 0, "data": node})
}

func (h *MainlineHandler) DeleteNode(c *gin.Context) {
	modelUID := strings.TrimSpace(c.Param("model_uid"))
	refID := strings.TrimSpace(c.Param("ref_id"))
	if scope := requestScope(c); !scope.IsUnrestricted() {
		bizID, resolveErr := h.topologyService.ResolveNodeBusinessID(c.Request.Context(), modelUID, refID)
		if resolveErr == nil && !requireWriteBusiness(c, bizID) {
			return
		}
	}
	if err := h.mainlineService.DeleteCustomNode(c.Request.Context(), modelUID, refID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 0, "data": gin.H{"message": "deleted"}})
}

func (h *MainlineHandler) MoveNode(c *gin.Context) {
	modelUID := strings.TrimSpace(c.Param("model_uid"))
	refID := strings.TrimSpace(c.Param("ref_id"))
	if scope := requestScope(c); !scope.IsUnrestricted() {
		bizID, resolveErr := h.topologyService.ResolveNodeBusinessID(c.Request.Context(), modelUID, refID)
		if resolveErr == nil && !requireWriteBusiness(c, bizID) {
			return
		}
	}
	var req types.MoveMainlineNodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	node, err := h.mainlineService.MoveCustomNode(c.Request.Context(), modelUID, refID, &req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 0, "data": node})
}
