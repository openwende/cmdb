package server

import (
	"gorm.io/gorm"

	"github.com/openwende/cmdb/server/internal/api/handlers"
	authn "github.com/openwende/cmdb/server/internal/auth"
	auditcore "github.com/openwende/cmdb/server/internal/core/audit"
	authcore "github.com/openwende/cmdb/server/internal/core/auth"
	"github.com/openwende/cmdb/server/internal/core/business"
	"github.com/openwende/cmdb/server/internal/core/business_custom_field"
	"github.com/openwende/cmdb/server/internal/core/cloud_area"
	"github.com/openwende/cmdb/server/internal/core/dynamic_group"
	"github.com/openwende/cmdb/server/internal/core/dynamic_model"
	"github.com/openwende/cmdb/server/internal/core/host"
	"github.com/openwende/cmdb/server/internal/core/host_membership"
	"github.com/openwende/cmdb/server/internal/core/instance"
	"github.com/openwende/cmdb/server/internal/core/mainline"
	"github.com/openwende/cmdb/server/internal/core/process"
	"github.com/openwende/cmdb/server/internal/core/resource_directory"
	"github.com/openwende/cmdb/server/internal/core/service_category"
	"github.com/openwende/cmdb/server/internal/core/service_template"
	"github.com/openwende/cmdb/server/internal/core/topology"
	"github.com/openwende/cmdb/server/internal/storage"
	"github.com/openwende/cmdb/server/pkg/config"
)

// Options controls optional runtime behaviors of the HTTP server.
type Options struct {
	// Version is reported by GET /health. Defaults to "dev" when empty.
	Version string
	// MainlineService allows callers (such as cmd/business-server after startup
	// seeding) to share an already-constructed mainline.Service instance.
	MainlineService mainline.Service
	// ScopeResolver overrides how user business access scopes are resolved for
	// both REST and /mcp. When nil, defaults to local auth_user_businesses lookup.
	ScopeResolver authn.ScopeResolver
}

// container is the single composition root for HTTP server dependencies.
// Every shared manager, service, and handler is constructed once here so all
// route groups observe identical wiring (e.g. JWT verification, ScopeResolver,
// host_membership audit channel, topology initializer).
type container struct {
	jwtManager     *authn.JWTManager
	scopeResolver  authn.ScopeResolver
	authMiddleware *authn.Middleware

	mainlineService       mainline.Service
	hostMembershipService host_membership.Service
	topologyService       topology.Service
	dynamicModelService   dynamic_model.Service

	authHandler                *handlers.AuthHandler
	businessHandler            *handlers.BusinessHandler
	hostHandler                *handlers.HostHandler
	hostDetailHandler          *handlers.HostDetailHandler
	cloudAreaHandler           *handlers.CloudAreaHandler
	dynamicModelHandler        *handlers.DynamicModelHandler
	instanceAggregateHandler   *handlers.InstanceAggregateHandler
	importExportHandler        *handlers.ImportExportHandler
	topologyHandler            *handlers.TopologyHandler
	mainlineHandler            *handlers.MainlineHandler
	processHandler             *handlers.ProcessHandler
	serviceTemplateHandler     *handlers.ServiceTemplateHandler
	serviceCategoryHandler     *handlers.ServiceCategoryHandler
	resourceDirectoryHandler   *handlers.ResourceDirectoryHandler
	dynamicGroupHandler        *handlers.DynamicGroupHandler
	businessCustomFieldHandler *handlers.BusinessCustomFieldHandler
	auditHandler               *handlers.AuditHandler
}

func newContainer(cfg *config.Config, db *gorm.DB, opts Options) *container {
	// Auth (single JWTManager + ScopeResolver shared by HTTP auth middleware, /auth, and /mcp)
	jwtManager := authn.NewJWTManager(cfg.Auth.JWT)
	authRepo := storage.NewAuthRepository(db)
	scopeResolver := opts.ScopeResolver
	if scopeResolver == nil {
		scopeResolver = authn.NewLookupScopeResolver(authRepo.ListBusinessIDsByUserID)
	}
	authMiddleware := authn.NewMiddlewareWithScope(jwtManager, scopeResolver)
	authService := authcore.NewService(authRepo, jwtManager)
	authHandler := handlers.NewAuthHandler(authService, jwtManager)

	// Shared topology & host-membership core services
	mainlineService := opts.MainlineService
	if mainlineService == nil {
		mainlineService = mainline.NewService(db)
	}
	hostMembershipService := host_membership.NewService(db, host_membership.NewResourceHistoryAuditRecorder())
	topologyService := topology.NewService(db, mainlineService, topology.WithHostMembership(hostMembershipService))
	topologyAggregateService := topology.NewAggregateService(db, topologyService, mainlineService)

	// Business domain
	businessRepo := storage.NewBusinessRepository(db)
	businessSetRepo := storage.NewBusinessSetRepository(db)
	personnelRepo := storage.NewBusinessPersonnelRepository(db)
	businessService := business.NewService(db, businessRepo, businessSetRepo, personnelRepo)
	businessService.SetTopologyInitializer(topologyService.InitializeBusinessTopology)
	businessHandler := handlers.NewBusinessHandler(businessService)
	businessHandler.SetBusinessGrantFunc(authRepo.GrantUserBusiness)

	// Host & cloud area domain
	hostRepo := storage.NewHostRepository(db)
	cloudAreaRepo := storage.NewCloudAreaRepository(db)
	hostService := host.NewService(hostRepo, cloudAreaRepo, host.WithAuditRecorder(host.NewResourceHistoryAuditRecorder(db)))
	cloudAreaService := cloud_area.NewService(cloudAreaRepo)
	hostHandler := handlers.NewHostHandler(hostService)
	hostDetailHandler := handlers.NewHostDetailHandler(storage.NewHostDetailRepository(db))
	cloudAreaHandler := handlers.NewCloudAreaHandler(cloudAreaService)

	// Dynamic/B-set model, aggregate instances, and import/export
	dynamicModelService := dynamic_model.NewService(db)
	dynamicModelHandler := handlers.NewDynamicModelHandler(dynamicModelService, db)
	instanceAggregateService := instance.NewAggregateService(db, dynamicModelService)
	instanceAggregateHandler := handlers.NewInstanceAggregateHandler(instanceAggregateService)
	importExportHandler := handlers.NewImportExportHandler(dynamicModelService, cfg.Server.UploadDir)

	// Topology & mainline handlers (both share the hms-wired topologyService)
	topologyHandler := handlers.NewTopologyHandler(topologyService, topologyAggregateService)
	mainlineHandler := handlers.NewMainlineHandler(mainlineService, topologyService)

	// Process, templates, categories, resource pool, dynamic groups, custom fields, audit
	processHandler := handlers.NewProcessHandler(process.NewService(db))
	serviceTemplateHandler := handlers.NewServiceTemplateHandler(service_template.NewService(db))
	serviceCategoryHandler := handlers.NewServiceCategoryHandler(service_category.NewService(db))
	resourceDirectoryService := resource_directory.NewService(db, resource_directory.WithHostMembership(hostMembershipService))
	resourceDirectoryHandler := handlers.NewResourceDirectoryHandler(resourceDirectoryService)
	dynamicGroupHandler := handlers.NewDynamicGroupHandler(dynamic_group.NewService(db))
	businessCustomFieldHandler := handlers.NewBusinessCustomFieldHandler(business_custom_field.NewService(db))
	auditHandler := handlers.NewAuditHandler(auditcore.NewService(storage.NewAuditRepository(db)))

	return &container{
		jwtManager:                 jwtManager,
		scopeResolver:              scopeResolver,
		authMiddleware:             authMiddleware,
		mainlineService:            mainlineService,
		hostMembershipService:      hostMembershipService,
		topologyService:            topologyService,
		dynamicModelService:        dynamicModelService,
		authHandler:                authHandler,
		businessHandler:            businessHandler,
		hostHandler:                hostHandler,
		hostDetailHandler:          hostDetailHandler,
		cloudAreaHandler:           cloudAreaHandler,
		dynamicModelHandler:        dynamicModelHandler,
		instanceAggregateHandler:   instanceAggregateHandler,
		importExportHandler:        importExportHandler,
		topologyHandler:            topologyHandler,
		mainlineHandler:            mainlineHandler,
		processHandler:             processHandler,
		serviceTemplateHandler:     serviceTemplateHandler,
		serviceCategoryHandler:     serviceCategoryHandler,
		resourceDirectoryHandler:   resourceDirectoryHandler,
		dynamicGroupHandler:        dynamicGroupHandler,
		businessCustomFieldHandler: businessCustomFieldHandler,
		auditHandler:               auditHandler,
	}
}
