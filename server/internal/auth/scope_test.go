package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/openwende/cmdb/server/internal/types"
	"github.com/openwende/cmdb/server/pkg/config"
)

func TestNewAccessScopeAndPredicates(t *testing.T) {
	uid := uuid.New()

	t.Run("admin has unrestricted business and pool access", func(t *testing.T) {
		scope := NewAccessScope(&CurrentUser{UserID: uid, Username: "admin", Roles: []string{types.AuthRoleAdmin}}, nil)
		require.True(t, scope.IsUnrestricted())
		require.True(t, scope.CanReadBusiness(999))
		require.True(t, scope.CanWriteBusiness(999))
		require.True(t, scope.CanAccessPool())
		require.True(t, scope.CanReadAuditSnapshots(nil))
	})

	t.Run("editor with assigned businesses normalizes IDs and gets pool access", func(t *testing.T) {
		scope := NewAccessScope(&CurrentUser{UserID: uid, Username: "ops", Roles: []string{types.AuthRoleEditor}}, []uint64{20, 0, 10, 20})
		require.False(t, scope.IsUnrestricted())
		require.Equal(t, []uint64{10, 20}, scope.AllowedBusinessIDs())
		require.Equal(t, []string{"10", "20"}, scope.AllowedBusinessIDStrings())
		require.True(t, scope.CanReadBusiness(10))
		require.True(t, scope.CanWriteBusiness(20))
		require.False(t, scope.CanReadBusiness(30))
		require.False(t, scope.CanWriteBusiness(30))
		require.False(t, scope.CanReadBusiness(0))
		require.True(t, scope.CanAccessPool())
	})

	t.Run("editor without assigned businesses has no pool or business access", func(t *testing.T) {
		scope := NewAccessScope(&CurrentUser{UserID: uid, Username: "ops-empty", Roles: []string{types.AuthRoleEditor}}, nil)
		require.False(t, scope.IsUnrestricted())
		require.Empty(t, scope.AllowedBusinessIDs())
		require.False(t, scope.CanReadBusiness(10))
		require.False(t, scope.CanWriteBusiness(10))
		require.False(t, scope.CanAccessPool())
	})

	t.Run("viewer with assigned business can read that business only and cannot write or access pool", func(t *testing.T) {
		scope := NewAccessScope(&CurrentUser{UserID: uid, Username: "viewer", Roles: []string{types.AuthRoleViewer}}, []uint64{10})
		require.False(t, scope.IsUnrestricted())
		require.True(t, scope.CanReadBusiness(10))
		require.False(t, scope.CanReadBusiness(20))
		require.False(t, scope.CanWriteBusiness(10))
		require.False(t, scope.CanAccessPool())
	})

	t.Run("host placement predicates enforce cross-business safety", func(t *testing.T) {
		editorA := NewAccessScope(&CurrentUser{UserID: uid, Username: "editorA", Roles: []string{types.AuthRoleEditor}}, []uint64{10})
		viewerA := NewAccessScope(&CurrentUser{UserID: uid, Username: "viewerA", Roles: []string{types.AuthRoleViewer}}, []uint64{10})

		biz10 := []types.HostPlacement{{Kind: types.HostPlacementBusiness, BusinessID: 10}}
		biz20 := []types.HostPlacement{{Kind: types.HostPlacementBusiness, BusinessID: 20}}
		pool := []types.HostPlacement{{Kind: types.HostPlacementPool, DirectoryID: 1}}
		shared := []types.HostPlacement{
			{Kind: types.HostPlacementBusiness, BusinessID: 10},
			{Kind: types.HostPlacementBusiness, BusinessID: 20},
		}

		require.True(t, editorA.CanReadHostPlacements(biz10))
		require.True(t, editorA.CanWriteHostPlacements(biz10))
		require.False(t, editorA.CanReadHostPlacements(biz20))
		require.False(t, editorA.CanWriteHostPlacements(biz20))
		require.True(t, editorA.CanReadHostPlacements(pool))
		require.True(t, editorA.CanWriteHostPlacements(pool))
		// Host shared between authorized biz 10 and unauthorized biz 20: readable, NOT writable!
		require.True(t, editorA.CanReadHostPlacements(shared))
		require.False(t, editorA.CanWriteHostPlacements(shared))

		require.True(t, viewerA.CanReadHostPlacements(biz10))
		require.False(t, viewerA.CanWriteHostPlacements(biz10))
		require.False(t, viewerA.CanReadHostPlacements(biz20))
		require.False(t, viewerA.CanReadHostPlacements(pool))
		require.False(t, viewerA.CanReadHostPlacements(nil))
	})

	t.Run("audit snapshot predicate supports numeric and string business_id", func(t *testing.T) {
		viewerA := NewAccessScope(&CurrentUser{UserID: uid, Username: "viewerA", Roles: []string{types.AuthRoleViewer}}, []uint64{1001})
		require.True(t, viewerA.CanReadAuditSnapshots(map[string]any{"business_id": "1001"}))
		require.True(t, viewerA.CanReadAuditSnapshots(nil, map[string]any{"business_id": float64(1001)}))
		require.False(t, viewerA.CanReadAuditSnapshots(map[string]any{"business_id": "1002"}))
		require.False(t, viewerA.CanReadAuditSnapshots(map[string]any{"directory_id": 1}))
	})
}

func TestLookupScopeResolverAndMiddlewareFailClosed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	jwt := NewJWTManager(config.JWTConfig{
		Secret:            "test-secret-please-change-1234567890",
		Issuer:            "test",
		AccessTokenExpiry: time.Hour,
	})

	adminID := uuid.New()
	viewerID := uuid.New()
	editorID := uuid.New()

	t.Run("ProtectAPI attaches resolved scope to request context", func(t *testing.T) {
		lookupCalls := 0
		resolver := NewLookupScopeResolver(func(_ context.Context, userID uuid.UUID) ([]uint64, error) {
			lookupCalls++
			if userID == editorID {
				return []uint64{7, 9}, nil
			}
			return nil, nil
		})
		mw := NewMiddlewareWithScope(jwt, resolver)

		router := gin.New()
		router.Use(mw.ProtectAPI())
		var captured AccessScope
		router.GET("/api/v1/probe", func(c *gin.Context) {
			var ok bool
			captured, ok = AccessScopeFromContext(c.Request.Context())
			require.True(t, ok)
			c.Status(http.StatusOK)
		})

		token, err := jwt.IssueToken(editorID, "editor", []string{types.AuthRoleEditor})
		require.NoError(t, err)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/probe", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		require.Equal(t, 1, lookupCalls)
		require.Equal(t, []uint64{7, 9}, captured.AllowedBusinessIDs())
		require.True(t, captured.CanAccessPool())

		// Admin skips lookup entirely
		adminToken, err := jwt.IssueToken(adminID, "admin", []string{types.AuthRoleAdmin})
		require.NoError(t, err)
		adminReq := httptest.NewRequest(http.MethodGet, "/api/v1/probe", nil)
		adminReq.Header.Set("Authorization", "Bearer "+adminToken)
		adminRec := httptest.NewRecorder()
		router.ServeHTTP(adminRec, adminReq)

		require.Equal(t, http.StatusOK, adminRec.Code)
		require.Equal(t, 1, lookupCalls, "admin should bypass per-business DB lookup")
		require.True(t, captured.IsUnrestricted())
	})

	t.Run("ProtectAPI fails closed when ScopeResolver errors and rejects viewer writes before lookup", func(t *testing.T) {
		lookupCalls := 0
		resolver := NewLookupScopeResolver(func(context.Context, uuid.UUID) ([]uint64, error) {
			lookupCalls++
			return nil, errors.New("iam backend unavailable")
		})
		mw := NewMiddlewareWithScope(jwt, resolver)

		router := gin.New()
		router.Use(mw.ProtectAPI())
		handlerReached := false
		router.GET("/api/v1/probe", func(c *gin.Context) {
			handlerReached = true
			c.Status(http.StatusOK)
		})
		router.POST("/api/v1/probe", func(c *gin.Context) {
			handlerReached = true
			c.Status(http.StatusOK)
		})

		viewerToken, err := jwt.IssueToken(viewerID, "viewer", []string{types.AuthRoleViewer})
		require.NoError(t, err)

		// Viewer POST must be rejected 403 without hitting failing scope resolver
		postReq := httptest.NewRequest(http.MethodPost, "/api/v1/probe", strings.NewReader(`{}`))
		postReq.Header.Set("Authorization", "Bearer "+viewerToken)
		postRec := httptest.NewRecorder()
		router.ServeHTTP(postRec, postReq)
		require.Equal(t, http.StatusForbidden, postRec.Code)
		require.Equal(t, 0, lookupCalls)
		require.False(t, handlerReached)

		// Viewer GET must fail closed with 500 when resolver fails
		getReq := httptest.NewRequest(http.MethodGet, "/api/v1/probe", nil)
		getReq.Header.Set("Authorization", "Bearer "+viewerToken)
		getRec := httptest.NewRecorder()
		router.ServeHTTP(getRec, getReq)
		require.Equal(t, http.StatusInternalServerError, getRec.Code)
		require.Equal(t, 1, lookupCalls)
		require.False(t, handlerReached)
	})
}
