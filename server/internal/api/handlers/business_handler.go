package handlers

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/openwende/cmdb/server/internal/api/response"
	"github.com/openwende/cmdb/server/internal/core/business"
	"github.com/openwende/cmdb/server/internal/types"
	"github.com/openwende/cmdb/server/pkg/apperrors"
)

type BusinessGrantFunc func(ctx context.Context, userID uuid.UUID, businessID uint64) error

type BusinessHandler struct {
	service      business.Service
	grantCreator BusinessGrantFunc
}

func NewBusinessHandler(service business.Service) *BusinessHandler {
	return &BusinessHandler{service: service}
}

// SetBusinessGrantFunc registers a hook to grant a non-admin creator access to
// a business they just created so it immediately appears in their scope.
func (h *BusinessHandler) SetBusinessGrantFunc(fn BusinessGrantFunc) {
	h.grantCreator = fn
}

// SetTopologyInitializer wires the topology initializer into the business service.
// Called from server setup after both services are constructed.
func (h *BusinessHandler) SetTopologyInitializer(fn business.TopologyInitializer) {
	h.service.SetTopologyInitializer(fn)
}

// CreateBusiness handles business creation
func (h *BusinessHandler) CreateBusiness(c *gin.Context) {
	var req types.CreateBusinessRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request format", "details": err.Error()})
		return
	}

	// Basic validation
	if strings.TrimSpace(req.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Business name is required"})
		return
	}

	if len(req.Name) > 100 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Business name must be less than 100 characters"})
		return
	}

	if req.Description != nil && len(*req.Description) > 500 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Business description must be less than 500 characters"})
		return
	}

	created, err := h.service.CreateBusiness(c.Request.Context(), &req)
	if err != nil {
		status := apperrors.HTTPStatus(err)
		c.JSON(status, apperrors.NewErrorResponse(err, ""))
		return
	}

	if scope := requestScope(c); !scope.IsUnrestricted() && h.grantCreator != nil {
		if uid := currentUserID(c); uid != nil {
			_ = h.grantCreator(c.Request.Context(), *uid, created.ID)
		}
	}

	c.JSON(http.StatusCreated, gin.H{
		"success": true,
		"data":    created,
		"message": "Business created successfully",
	})
}

// ListBusinesses handles listing businesses with pagination
func (h *BusinessHandler) ListBusinesses(c *gin.Context) {
	limitStr := c.DefaultQuery("limit", "20")
	offsetStr := c.DefaultQuery("offset", "0")

	limit, err := strconv.Atoi(limitStr)
	if err != nil || limit <= 0 || limit > 100 {
		limit = 20
	}

	offset, err := strconv.Atoi(offsetStr)
	if err != nil || offset < 0 {
		offset = 0
	}

	tenantID := types.SystemTenantID

	businesses, total, err := h.service.ListBusinesses(c.Request.Context(), tenantID, limit, offset)
	if err != nil {
		status := apperrors.HTTPStatus(err)
		c.JSON(status, apperrors.NewErrorResponse(err, ""))
		return
	}

	// R8：businesses 列表收口为统一响应规范 {code,data:{items,pagination}}。
	// 旧字段(success/total/limit/offset)的消费端已全部迁到 pagination（概览/Home/业务列表），
	// 故此处移除旧字段。其余调用方只读 items（标准 data 中保留）。
	response.List(c, businesses, offset/limit+1, limit, int64(total))
}

// GetBusiness handles retrieving a single business
func (h *BusinessHandler) GetBusiness(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Business ID is required"})
		return
	}
	businessID, err := strconv.ParseUint(id, 10, 64)
	if err != nil || businessID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid business ID format"})
		return
	}
	if !requireReadBusiness(c, businessID) {
		return
	}

	tenantID := types.SystemTenantID

	business, err := h.service.GetBusiness(c.Request.Context(), tenantID, businessID)
	if err != nil {
		status := apperrors.HTTPStatus(err)
		c.JSON(status, apperrors.NewErrorResponse(err, ""))
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    business,
	})
}

// UpdateBusiness handles updating a business
func (h *BusinessHandler) UpdateBusiness(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Business ID is required"})
		return
	}
	businessID, err := strconv.ParseUint(id, 10, 64)
	if err != nil || businessID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid business ID format"})
		return
	}
	if !requireWriteBusiness(c, businessID) {
		return
	}

	var req types.UpdateBusinessRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request format", "details": err.Error()})
		return
	}

	if req.Name != nil && strings.TrimSpace(*req.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Business name cannot be empty"})
		return
	}

	tenantID := types.SystemTenantID

	business, err := h.service.UpdateBusiness(c.Request.Context(), tenantID, businessID, &req)
	if err != nil {
		status := apperrors.HTTPStatus(err)
		c.JSON(status, apperrors.NewErrorResponse(err, ""))
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    business,
		"message": "Business updated successfully",
	})
}

// DeleteBusiness handles deleting a business
func (h *BusinessHandler) DeleteBusiness(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Business ID is required"})
		return
	}
	businessID, err := strconv.ParseUint(id, 10, 64)
	if err != nil || businessID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid business ID format"})
		return
	}
	if !requireWriteBusiness(c, businessID) {
		return
	}

	tenantID := types.SystemTenantID

	err = h.service.DeleteBusiness(c.Request.Context(), tenantID, businessID)
	if err != nil {
		status := apperrors.HTTPStatus(err)
		c.JSON(status, apperrors.NewErrorResponse(err, ""))
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Business deleted successfully",
	})
}

// CreateBusinessSet handles business set creation
func (h *BusinessHandler) CreateBusinessSet(c *gin.Context) {
	var req types.CreateBusinessSetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request format", "details": err.Error()})
		return
	}

	if strings.TrimSpace(req.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Business set name is required"})
		return
	}
	if req.BusinessID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "BusinessID is required"})
		return
	}
	if !requireWriteBusiness(c, req.BusinessID) {
		return
	}

	businessSet, err := h.service.CreateBusinessSet(c.Request.Context(), &req)
	if err != nil {
		status := apperrors.HTTPStatus(err)
		c.JSON(status, apperrors.NewErrorResponse(err, ""))
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"success": true,
		"data":    businessSet,
		"message": "Business set created successfully",
	})
}

// GetBusinessSet handles retrieving a single business set
func (h *BusinessHandler) GetBusinessSet(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Business set ID is required"})
		return
	}
	if _, err := uuid.Parse(id); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid business set ID format"})
		return
	}

	tenantID := types.SystemTenantID

	businessSet, err := h.service.GetBusinessSet(c.Request.Context(), tenantID, id)
	if err != nil {
		status := apperrors.HTTPStatus(err)
		c.JSON(status, apperrors.NewErrorResponse(err, ""))
		return
	}
	if !h.requireBusinessSetAccess(c, businessSet.ID, false) {
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    businessSet,
	})
}

// ListBusinessSets handles listing business sets with pagination
func (h *BusinessHandler) ListBusinessSets(c *gin.Context) {
	limitStr := c.DefaultQuery("limit", "20")
	offsetStr := c.DefaultQuery("offset", "0")

	limit, err := strconv.Atoi(limitStr)
	if err != nil || limit <= 0 || limit > 100 {
		limit = 20
	}

	offset, err := strconv.Atoi(offsetStr)
	if err != nil || offset < 0 {
		offset = 0
	}

	tenantID := types.SystemTenantID

	businessSets, total, err := h.service.ListBusinessSets(c.Request.Context(), tenantID, limit, offset)
	if err != nil {
		status := apperrors.HTTPStatus(err)
		c.JSON(status, apperrors.NewErrorResponse(err, ""))
		return
	}

	// R8：business-sets 列表收口为统一响应规范 {code,data:{items,pagination}}（对齐 ListBusinesses）。
	// 消费端 BusinessStore 只读 data.items（标准 data 中保留），旧 success/total/limit/offset 移除。
	response.List(c, businessSets, offset/limit+1, limit, int64(total))
}

// UpdateBusinessSet handles updating a business set
func (h *BusinessHandler) UpdateBusinessSet(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Business set ID is required"})
		return
	}
	businessSetUUID, err := uuid.Parse(id)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid business set ID format"})
		return
	}
	if !h.requireBusinessSetAccess(c, businessSetUUID, true) {
		return
	}

	var req types.UpdateBusinessSetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request format", "details": err.Error()})
		return
	}

	if req.Name != nil && strings.TrimSpace(*req.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Business set name cannot be empty"})
		return
	}

	tenantID := types.SystemTenantID

	businessSet, err := h.service.UpdateBusinessSet(c.Request.Context(), tenantID, id, &req)
	if err != nil {
		status := apperrors.HTTPStatus(err)
		c.JSON(status, apperrors.NewErrorResponse(err, ""))
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    businessSet,
		"message": "Business set updated successfully",
	})
}

// DeleteBusinessSet handles deleting a business set
func (h *BusinessHandler) DeleteBusinessSet(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Business set ID is required"})
		return
	}
	businessSetUUID, err := uuid.Parse(id)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid business set ID format"})
		return
	}
	if !h.requireBusinessSetAccess(c, businessSetUUID, true) {
		return
	}

	tenantID := types.SystemTenantID

	err = h.service.DeleteBusinessSet(c.Request.Context(), tenantID, id)
	if err != nil {
		status := apperrors.HTTPStatus(err)
		c.JSON(status, apperrors.NewErrorResponse(err, ""))
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Business set deleted successfully",
	})
}

// AddBusinessToSet handles adding a business to a business set
func (h *BusinessHandler) AddBusinessToSet(c *gin.Context) {
	businessSetID := c.Param("id")
	if businessSetID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Business set ID is required"})
		return
	}
	businessSetUUID, err := uuid.Parse(businessSetID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid business set ID format"})
		return
	}

	var req types.AddBusinessToSetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request format", "details": err.Error()})
		return
	}

	if req.BusinessID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Business ID is required"})
		return
	}
	if !h.requireBusinessSetAccess(c, businessSetUUID, true) || !requireWriteBusiness(c, req.BusinessID) {
		return
	}

	err = h.service.AddBusinessToSet(c.Request.Context(), businessSetUUID, &req)
	if err != nil {
		status := apperrors.HTTPStatus(err)
		c.JSON(status, apperrors.NewErrorResponse(err, ""))
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Business added to set successfully",
	})
}

// RemoveBusinessFromSet handles removing a business from a business set
func (h *BusinessHandler) RemoveBusinessFromSet(c *gin.Context) {
	businessSetID := c.Param("id")
	businessID := c.Param("business_id")

	if businessSetID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Business set ID is required"})
		return
	}
	if businessID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Business ID is required"})
		return
	}

	businessSetUUID, err := uuid.Parse(businessSetID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid business set ID format"})
		return
	}

	bizID, err := strconv.ParseUint(businessID, 10, 64)
	if err != nil || bizID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid business ID format"})
		return
	}
	if !h.requireBusinessSetAccess(c, businessSetUUID, true) || !requireWriteBusiness(c, bizID) {
		return
	}

	err = h.service.RemoveBusinessFromSet(c.Request.Context(), businessSetUUID, bizID)
	if err != nil {
		status := apperrors.HTTPStatus(err)
		c.JSON(status, apperrors.NewErrorResponse(err, ""))
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Business removed from set successfully",
	})
}

// ListBusinessSetMembers handles listing all businesses in a business set
func (h *BusinessHandler) ListBusinessSetMembers(c *gin.Context) {
	businessSetID := c.Param("id")
	if businessSetID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Business set ID is required"})
		return
	}

	businessSetUUID, err := uuid.Parse(businessSetID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid business set ID format"})
		return
	}

	members, err := h.service.ListBusinessSetMembers(c.Request.Context(), businessSetUUID)
	if err != nil {
		status := apperrors.HTTPStatus(err)
		c.JSON(status, apperrors.NewErrorResponse(err, ""))
		return
	}

	scope := requestScope(c)
	if !scope.IsUnrestricted() {
		filtered := make([]uint64, 0, len(members))
		for _, bizID := range members {
			if scope.CanReadBusiness(bizID) {
				filtered = append(filtered, bizID)
			}
		}
		if len(filtered) == 0 && len(members) > 0 {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: no access to business set"})
			return
		}
		members = filtered
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"business_ids": members,
			"count":        len(members),
		},
	})
}

func (h *BusinessHandler) requireBusinessSetAccess(c *gin.Context, setID uuid.UUID, write bool) bool {
	scope := requestScope(c)
	if scope.IsUnrestricted() {
		return true
	}
	members, err := h.service.ListBusinessSetMembers(c.Request.Context(), setID)
	if err != nil {
		status := apperrors.HTTPStatus(err)
		c.JSON(status, apperrors.NewErrorResponse(err, ""))
		return false
	}
	for _, bizID := range members {
		if write {
			if scope.CanWriteBusiness(bizID) {
				return true
			}
		} else if scope.CanReadBusiness(bizID) {
			return true
		}
	}
	c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: no access to business set"})
	return false
}
