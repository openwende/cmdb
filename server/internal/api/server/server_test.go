package server

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/openwende/cmdb/server/internal/storage"
	"github.com/openwende/cmdb/server/internal/types"
	"github.com/openwende/cmdb/server/pkg/config"
)

var registerNoopDriverOnce sync.Once

type noopSQLDriver struct{}
type noopSQLConn struct{}

func (noopSQLDriver) Open(string) (driver.Conn, error) { return noopSQLConn{}, nil }
func (noopSQLConn) Prepare(string) (driver.Stmt, error) {
	return nil, driver.ErrSkip
}
func (noopSQLConn) Close() error              { return nil }
func (noopSQLConn) Begin() (driver.Tx, error) { return nil, driver.ErrSkip }
func (noopSQLConn) Ping(context.Context) error {
	return nil
}

func newTestConfig(t *testing.T) *config.Config {
	t.Helper()
	return &config.Config{
		Server: config.ServerConfig{
			Host:        "127.0.0.1",
			Port:        8080,
			Mode:        "test",
			ReadTimeout: 10 * time.Second,
			IdleTimeout: 60 * time.Second,
			UploadDir:   t.TempDir(),
			CORS: config.CORSConfig{
				Enabled:          true,
				AllowOrigins:     []string{"*"},
				AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
				AllowHeaders:     []string{"Authorization", "Content-Type"},
				AllowCredentials: false,
				MaxAge:           86400,
			},
		},
		Auth: config.AuthConfig{
			JWT: config.JWTConfig{
				Secret:            "0123456789abcdef0123456789abcdef0123456789abcdef",
				Issuer:            "test-cmdb",
				AccessTokenExpiry: time.Hour,
			},
		},
	}
}

func newTestDatabase(t *testing.T) *storage.Database {
	t.Helper()
	registerNoopDriverOnce.Do(func() {
		sql.Register("cmdb_server_test_noop", noopSQLDriver{})
	})
	sqlDB, err := sql.Open("cmdb_server_test_noop", "")
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	gormDB, err := gorm.Open(
		postgres.New(postgres.Config{Conn: sqlDB, PreferSimpleProtocol: true}),
		&gorm.Config{Logger: logger.Default.LogMode(logger.Silent)},
	)
	require.NoError(t, err)
	return storage.NewDatabaseFromGORM(gormDB)
}

func TestCORSMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)

	newRouter := func(cfg config.CORSConfig) *gin.Engine {
		r := gin.New()
		r.Use(newCORSMiddleware(cfg))
		r.GET("/ping", func(c *gin.Context) { c.String(http.StatusOK, "pong") })
		return r
	}

	t.Run("disabled emits no CORS headers", func(t *testing.T) {
		r := newRouter(config.CORSConfig{Enabled: false, AllowOrigins: []string{"*"}})
		req := httptest.NewRequest(http.MethodGet, "/ping", nil)
		req.Header.Set("Origin", "https://example.com")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		require.Empty(t, rec.Header().Get("Access-Control-Allow-Origin"))
	})

	t.Run("explicit origin allows matching origin and credentials", func(t *testing.T) {
		r := newRouter(config.CORSConfig{
			Enabled:          true,
			AllowOrigins:     []string{"https://cmdb.example.com", "http://localhost:5173"},
			AllowMethods:     []string{"GET", "POST"},
			AllowHeaders:     []string{"Authorization", "Content-Type"},
			ExposeHeaders:    []string{"X-Request-ID"},
			AllowCredentials: true,
			MaxAge:           3600,
		})

		req := httptest.NewRequest(http.MethodOptions, "/ping", nil)
		req.Header.Set("Origin", "https://cmdb.example.com")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		require.Equal(t, http.StatusNoContent, rec.Code)
		require.Equal(t, "https://cmdb.example.com", rec.Header().Get("Access-Control-Allow-Origin"))
		require.Equal(t, "Origin", rec.Header().Get("Vary"))
		require.Equal(t, "true", rec.Header().Get("Access-Control-Allow-Credentials"))
		require.Equal(t, "GET, POST", rec.Header().Get("Access-Control-Allow-Methods"))
		require.Equal(t, "Authorization, Content-Type", rec.Header().Get("Access-Control-Allow-Headers"))
		require.Equal(t, "X-Request-ID", rec.Header().Get("Access-Control-Expose-Headers"))
		require.Equal(t, "3600", rec.Header().Get("Access-Control-Max-Age"))
	})

	t.Run("explicit origin rejects disallowed origin", func(t *testing.T) {
		r := newRouter(config.CORSConfig{
			Enabled:          true,
			AllowOrigins:     []string{"https://cmdb.example.com"},
			AllowCredentials: true,
		})

		preflight := httptest.NewRequest(http.MethodOptions, "/ping", nil)
		preflight.Header.Set("Origin", "https://evil.example.com")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, preflight)

		require.Equal(t, http.StatusForbidden, rec.Code)
		require.Empty(t, rec.Header().Get("Access-Control-Allow-Origin"))
		require.Empty(t, rec.Header().Get("Access-Control-Allow-Credentials"))

		getReq := httptest.NewRequest(http.MethodGet, "/ping", nil)
		getReq.Header.Set("Origin", "https://evil.example.com")
		getRec := httptest.NewRecorder()
		r.ServeHTTP(getRec, getReq)

		require.Equal(t, http.StatusOK, getRec.Code)
		require.Empty(t, getRec.Header().Get("Access-Control-Allow-Origin"))
	})

	t.Run("wildcard origin never sets credentials and expands wildcard headers without X-Tenant-ID", func(t *testing.T) {
		r := newRouter(config.CORSConfig{
			Enabled:          true,
			AllowOrigins:     []string{"*"},
			AllowHeaders:     []string{"*"},
			AllowCredentials: true,
		})

		req := httptest.NewRequest(http.MethodOptions, "/ping", nil)
		req.Header.Set("Origin", "https://any.example.com")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		require.Equal(t, http.StatusNoContent, rec.Code)
		require.Equal(t, "*", rec.Header().Get("Access-Control-Allow-Origin"))
		require.Empty(t, rec.Header().Get("Access-Control-Allow-Credentials"))
		require.Contains(t, rec.Header().Get("Access-Control-Allow-Headers"), "Authorization")
		require.NotContains(t, rec.Header().Get("Access-Control-Allow-Headers"), "X-Tenant-ID")
	})
}

func TestServerV2RoutesGatedByCompatOption(t *testing.T) {
	gin.SetMode(gin.TestMode)

	issueViewerToken := func(t *testing.T, srv *Server) string {
		t.Helper()
		token, err := srv.deps.jwtManager.IssueToken(
			uuid.New(),
			"viewer",
			[]string{types.AuthRoleViewer},
		)
		require.NoError(t, err)
		return token
	}

	t.Run("disabled by default", func(t *testing.T) {
		srv := New(newTestConfig(t), newTestDatabase(t), Options{})
		require.Nil(t, srv.deps.resourceGraphHandler)

		for _, route := range srv.router.Routes() {
			require.NotContains(t, route.Path, "/api/v2")
		}

		req := httptest.NewRequest(http.MethodGet, "/api/v2/types", nil)
		req.Header.Set("Authorization", "Bearer "+issueViewerToken(t, srv))
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		require.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("enabled when compat flag is true", func(t *testing.T) {
		srv := New(newTestConfig(t), newTestDatabase(t), Options{EnableCompatV2Routes: true})
		require.NotNil(t, srv.deps.resourceGraphHandler)

		found := false
		for _, route := range srv.router.Routes() {
			if route.Path == "/api/v2/types" && route.Method == http.MethodGet {
				found = true
				break
			}
		}
		require.True(t, found, "expected GET /api/v2/types to be registered when compat v2 is enabled")
	})
}

func TestServerHealthReportsBuildVersion(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("uses configured version", func(t *testing.T) {
		srv := New(newTestConfig(t), newTestDatabase(t), Options{Version: "v0.9.0-stage1"})
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

		require.Equal(t, http.StatusOK, rec.Code)
		var body map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		require.Equal(t, "healthy", body["status"])
		require.Equal(t, "v0.9.0-stage1", body["version"])
	})

	t.Run("defaults to dev when empty", func(t *testing.T) {
		srv := New(newTestConfig(t), newTestDatabase(t), Options{})
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

		require.Equal(t, http.StatusOK, rec.Code)
		var body map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		require.Equal(t, "dev", body["version"])
	})
}

func TestServerCompositionRootSharesCoreServices(t *testing.T) {
	gin.SetMode(gin.TestMode)

	srv := New(newTestConfig(t), newTestDatabase(t), Options{})
	require.NotNil(t, srv.deps.jwtManager)
	require.Same(t, srv.deps.jwtManager, srv.deps.authMiddleware.Manager())
	require.NotNil(t, srv.deps.mainlineService)
	require.NotNil(t, srv.deps.hostMembershipService)
	require.NotNil(t, srv.deps.topologyService)
	require.NotNil(t, srv.deps.dynamicModelService)
	require.NotNil(t, srv.deps.topologyHandler)
	require.NotNil(t, srv.deps.mainlineHandler)
}
