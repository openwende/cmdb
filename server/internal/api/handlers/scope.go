package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/openwende/cmdb/server/internal/auth"
)

func requestScope(c *gin.Context) auth.AccessScope {
	return auth.EffectiveScope(c.Request.Context())
}

func requireReadBusiness(c *gin.Context, businessID uint64) bool {
	if !requestScope(c).CanReadBusiness(businessID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: no access to business"})
		return false
	}
	return true
}

func requireWriteBusiness(c *gin.Context, businessID uint64) bool {
	if !requestScope(c).CanWriteBusiness(businessID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: no write access to business"})
		return false
	}
	return true
}

func requirePoolAccess(c *gin.Context) bool {
	if !requestScope(c).CanAccessPool() {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: no access to resource pool"})
		return false
	}
	return true
}
