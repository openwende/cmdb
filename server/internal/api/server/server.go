package server

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/openwende/cmdb/server/internal/mcpserver"
	"github.com/openwende/cmdb/server/internal/storage"
	"github.com/openwende/cmdb/server/pkg/config"
)

type Server struct {
	config     *config.Config
	version    string
	router     *gin.Engine
	httpServer *http.Server
	deps       *container
}

// New builds the HTTP server and wires all services/handlers through a single
// composition root.
func New(cfg *config.Config, db *storage.Database, opts Options) *Server {
	if cfg.Server.Mode == "release" {
		gin.SetMode(gin.ReleaseMode)
	}

	version := strings.TrimSpace(opts.Version)
	if version == "" {
		version = "dev"
	}

	router := gin.Default()
	deps := newContainer(cfg, db.DB(), opts)

	s := &Server{
		config:  cfg,
		version: version,
		router:  router,
		deps:    deps,
	}

	s.setupRoutes(db)
	return s
}

// Handler returns the underlying HTTP handler (useful for tests).
func (s *Server) Handler() http.Handler {
	return s.router
}

// Routes returns every registered Gin route on this server.
func (s *Server) Routes() []gin.RouteInfo {
	return s.router.Routes()
}

var registerContractNoopDriverOnce sync.Once

type contractNoopDriver struct{}
type contractNoopConn struct{}

func (contractNoopDriver) Open(string) (driver.Conn, error) { return contractNoopConn{}, nil }
func (contractNoopConn) Prepare(string) (driver.Stmt, error) {
	return nil, driver.ErrSkip
}
func (contractNoopConn) Close() error              { return nil }
func (contractNoopConn) Begin() (driver.Tx, error) { return nil, driver.ErrSkip }
func (contractNoopConn) Ping(context.Context) error {
	return nil
}

// LiveRoutes constructs the canonical HTTP route table without requiring a live
// database connection, used by OpenAPI/TypeScript contract generation and drift tests.
func LiveRoutes() ([]gin.RouteInfo, error) {
	prevMode := gin.Mode()
	gin.SetMode(gin.TestMode)
	defer gin.SetMode(prevMode)

	registerContractNoopDriverOnce.Do(func() {
		sql.Register("cmdb_contract_noop", contractNoopDriver{})
	})
	sqlDB, err := sql.Open("cmdb_contract_noop", "")
	if err != nil {
		return nil, err
	}
	defer func() { _ = sqlDB.Close() }()

	gormDB, err := gorm.Open(
		postgres.New(postgres.Config{Conn: sqlDB, PreferSimpleProtocol: true}),
		&gorm.Config{Logger: logger.Default.LogMode(logger.Silent)},
	)
	if err != nil {
		return nil, err
	}

	cfg := &config.Config{
		Server: config.ServerConfig{
			Mode:      "test",
			UploadDir: os.TempDir(),
		},
		Auth: config.AuthConfig{
			JWT: config.JWTConfig{
				Secret:            "contract-inspection-only-not-used-for-signing-123456",
				Issuer:            "cmdb-contract",
				AccessTokenExpiry: time.Hour,
			},
		},
	}

	srv := New(cfg, storage.NewDatabaseFromGORM(gormDB), Options{Version: "contract"})
	return srv.Routes(), nil
}

func (s *Server) setupRoutes(db *storage.Database) {
	s.router.Use(newCORSMiddleware(s.config.Server.CORS))
	s.router.Use(s.deps.authMiddleware.ProtectAPI())

	// Health check
	s.router.GET("/health", func(c *gin.Context) {
		dbStatus := "Connected"
		status := "healthy"
		if err := db.Ping(); err != nil {
			dbStatus = "Error: " + err.Error()
			status = "unhealthy"
		}

		c.JSON(http.StatusOK, gin.H{
			"status":    status,
			"timestamp": time.Now(),
			"version":   s.version,
			"database":  "PostgreSQL (" + dbStatus + ")",
		})
	})

	// API v1
	v1 := s.router.Group("/api/v1")
	{
		authAPI := v1.Group("/auth")
		{
			authAPI.POST("/login", s.deps.authHandler.Login)
			authAPI.GET("/me", s.deps.authHandler.Me)
			authAPI.GET("/user-options", s.deps.authHandler.ListUserOptions)
			adminAuthAPI := authAPI.Group("/users")
			adminAuthAPI.Use(s.deps.authMiddleware.RequireAdmin())
			{
				adminAuthAPI.GET("", s.deps.authHandler.ListUsers)
				adminAuthAPI.POST("", s.deps.authHandler.CreateUser)
				adminAuthAPI.PUT("/:id", s.deps.authHandler.UpdateUser)
				adminAuthAPI.PUT("/:id/password", s.deps.authHandler.ResetPassword)
			}
		}

		// Business Domains
		businessAPI := v1.Group("/businesses")
		{
			businessAPI.POST("", s.deps.businessHandler.CreateBusiness)
			businessAPI.GET("", s.deps.businessHandler.ListBusinesses)
			businessAPI.GET("/:id", s.deps.businessHandler.GetBusiness)
			businessAPI.PUT("/:id", s.deps.businessHandler.UpdateBusiness)
			businessAPI.DELETE("/:id", s.deps.businessHandler.DeleteBusiness)
		}

		businessSetAPI := v1.Group("/business-sets")
		{
			businessSetAPI.POST("", s.deps.businessHandler.CreateBusinessSet)
			businessSetAPI.GET("", s.deps.businessHandler.ListBusinessSets)
			businessSetAPI.GET("/:id", s.deps.businessHandler.GetBusinessSet)
			businessSetAPI.PUT("/:id", s.deps.businessHandler.UpdateBusinessSet)
			businessSetAPI.DELETE("/:id", s.deps.businessHandler.DeleteBusinessSet)

			// Member management
			businessSetAPI.POST("/:id/members", s.deps.businessHandler.AddBusinessToSet)
			businessSetAPI.GET("/:id/members", s.deps.businessHandler.ListBusinessSetMembers)
			businessSetAPI.DELETE("/:id/members/:business_id", s.deps.businessHandler.RemoveBusinessFromSet)
		}
	}

	// Host & Cloud Area APIs
	registerHostRoutes(s.router, s.deps.hostHandler, s.deps.hostDetailHandler, s.deps.cloudAreaHandler)

	// Dynamic Model & Aggregate Instance APIs
	registerDynamicModelRoutes(s.router, s.deps.dynamicModelHandler)
	registerInstanceAggregateRoutes(s.router, s.deps.instanceAggregateHandler, s.deps.dynamicModelHandler)

	// Import/Export APIs
	registerImportExportRoutes(s.router, s.deps.importExportHandler)

	// Business Topology & Mainline APIs
	registerTopologyRoutes(s.router, s.deps.topologyHandler)
	registerMainlineRoutes(s.router, s.deps.mainlineHandler)

	// Process, Templates, Resource Pool, Dynamic Groups, Custom Fields
	registerProcessRoutes(s.router, s.deps.processHandler)
	registerServiceTemplateRoutes(s.router, s.deps.serviceTemplateHandler)
	registerServiceCategoryRoutes(s.router, s.deps.serviceCategoryHandler)
	registerResourcePoolRoutes(s.router, s.deps.resourceDirectoryHandler)
	registerDynamicGroupRoutes(s.router, s.deps.dynamicGroupHandler)
	registerBusinessCustomFieldRoutes(s.router, s.deps.businessCustomFieldHandler)

	// Audit APIs
	registerAuditRoutes(s.router, s.deps.auditHandler)

	// MCP（Agent 工具）
	// 挂在 /api 之外：ProtectAPI 要求 POST 必须是写角色，而 MCP 的只读调用也走 POST；
	// /mcp 复用同一 JWTManager 与 ScopeResolver，只读工具与 REST 保持同一业务权限口径（ADR-5）。
	s.router.Any("/mcp", gin.WrapH(mcpserver.NewHandler(db.DB(), s.deps.jwtManager, s.deps.scopeResolver)))
}

func (s *Server) Run() error {
	addr := s.config.Server.GetAddress()
	s.httpServer = &http.Server{
		Addr:              addr,
		Handler:           s.router,
		ReadHeaderTimeout: s.config.Server.ReadTimeout,
		IdleTimeout:       s.config.Server.IdleTimeout,
	}

	return s.httpServer.ListenAndServe()
}

func (s *Server) Shutdown(ctx context.Context) error {
	return s.httpServer.Shutdown(ctx)
}
