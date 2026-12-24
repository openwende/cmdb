package contract

import (
	"fmt"
	"net/http"
	"reflect"
	"sort"
	"strings"

	"github.com/openwende/cmdb/server/internal/api/handlers"
	"github.com/openwende/cmdb/server/internal/api/response"
	"github.com/openwende/cmdb/server/internal/types"
)

// RouteInfo mirrors gin.RouteInfo without coupling contract generation to Gin.
type RouteInfo struct {
	Method string
	Path   string
}

// EndpointSpec describes a single REST endpoint backed by actual Go DTO types.
type EndpointSpec struct {
	Method         string
	Path           string
	Tag            string
	Summary        string
	Public         bool
	RequestBody    reflect.Type
	Response       reflect.Type
	ResponseStatus int
	ContentType    string
}

// Envelope & wire-shape helper structs reflected directly into OpenAPI & TS.
type HealthResponse struct {
	Status    string `json:"status"`
	Timestamp string `json:"timestamp"`
	Version   string `json:"version"`
	Database  string `json:"database"`
}

type ErrorResponse struct {
	Code  int    `json:"code,omitempty"`
	Error string `json:"error"`
}

type MessagePayload struct {
	Message string `json:"message"`
}

type CodeEnvelope[T any] struct {
	Code int `json:"code"`
	Data T   `json:"data"`
}

type ListPage[T any] struct {
	Items      []T                 `json:"items"`
	Pagination response.Pagination `json:"pagination"`
}

type ListEnvelope[T any] struct {
	Code int         `json:"code"`
	Data ListPage[T] `json:"data"`
}

type AuditListData struct {
	Count int64                 `json:"count"`
	Info  []types.AuditLogEntry `json:"info"`
}

type SuccessDataEnvelope[T any] struct {
	Success bool   `json:"success"`
	Data    T      `json:"data"`
	Message string `json:"message,omitempty"`
}

type UpsertInstanceResult struct {
	ResourceID uint64 `json:"resource_id"`
	Message    string `json:"message"`
}

type ResetPasswordResponse struct {
	Success bool `json:"success"`
}

type MoveSetRequest struct {
	TargetBusinessID uint64 `json:"target_business_id" binding:"required"`
}

type MoveModuleRequest struct {
	TargetSetID uint64 `json:"target_set_id" binding:"required"`
}

type TransferHostsToPoolRequest struct {
	HostIDs     []string `json:"host_ids" binding:"required"`
	DirectoryID *uint64  `json:"directory_id,omitempty"`
}

func typ[T any]() reflect.Type {
	var zero T
	return reflect.TypeOf(zero)
}

// EndpointSpecs is the authoritative REST API contract registry.
// Every live /api/v1/* and /health route MUST appear here, and every entry here
// MUST be mounted on the live Gin engine (enforced by TestOpenAPIRouteCoverage).
func EndpointSpecs() []EndpointSpec {
	return []EndpointSpec{
		// Health
		{Method: http.MethodGet, Path: "/health", Tag: "System", Summary: "Health check", Public: true, Response: typ[HealthResponse]()},

		// Auth
		{Method: http.MethodPost, Path: "/api/v1/auth/login", Tag: "Auth", Summary: "Sign in with username and password", Public: true, RequestBody: typ[types.AuthLoginRequest](), Response: typ[types.AuthLoginResponse]()},
		{Method: http.MethodGet, Path: "/api/v1/auth/me", Tag: "Auth", Summary: "Get current authenticated user profile and business scope", Response: typ[types.AuthUserProfile]()},
		{Method: http.MethodGet, Path: "/api/v1/auth/user-options", Tag: "Auth", Summary: "List active users for personnel selectors", Response: typ[types.AuthUserOptionsResponse]()},
		{Method: http.MethodGet, Path: "/api/v1/auth/users", Tag: "Auth", Summary: "List managed users (admin only)", Response: typ[types.AuthListUsersResponse]()},
		{Method: http.MethodPost, Path: "/api/v1/auth/users", Tag: "Auth", Summary: "Create managed user with role and business scope (admin only)", RequestBody: typ[types.AuthCreateUserRequest](), Response: typ[types.AuthManagedUser](), ResponseStatus: http.StatusCreated},
		{Method: http.MethodPut, Path: "/api/v1/auth/users/:id", Tag: "Auth", Summary: "Update managed user role, status, and business scope (admin only)", RequestBody: typ[types.AuthUpdateUserRequest](), Response: typ[types.AuthManagedUser]()},
		{Method: http.MethodPut, Path: "/api/v1/auth/users/:id/password", Tag: "Auth", Summary: "Reset user password (admin only)", RequestBody: typ[types.AuthResetPasswordRequest](), Response: typ[ResetPasswordResponse]()},

		// Businesses & Business Sets
		{Method: http.MethodPost, Path: "/api/v1/businesses", Tag: "Business", Summary: "Create business", RequestBody: typ[types.CreateBusinessRequest](), Response: typ[SuccessDataEnvelope[types.Business]](), ResponseStatus: http.StatusCreated},
		{Method: http.MethodGet, Path: "/api/v1/businesses", Tag: "Business", Summary: "List authorized businesses", Response: typ[ListEnvelope[types.Business]]()},
		{Method: http.MethodGet, Path: "/api/v1/businesses/:id", Tag: "Business", Summary: "Get business detail", Response: typ[SuccessDataEnvelope[types.Business]]()},
		{Method: http.MethodPut, Path: "/api/v1/businesses/:id", Tag: "Business", Summary: "Update business", RequestBody: typ[types.UpdateBusinessRequest](), Response: typ[SuccessDataEnvelope[types.Business]]()},
		{Method: http.MethodDelete, Path: "/api/v1/businesses/:id", Tag: "Business", Summary: "Delete business", Response: typ[MessagePayload]()},

		{Method: http.MethodPost, Path: "/api/v1/business-sets", Tag: "BusinessSet", Summary: "Create business set", RequestBody: typ[types.CreateBusinessSetRequest](), Response: typ[SuccessDataEnvelope[types.BusinessSet]](), ResponseStatus: http.StatusCreated},
		{Method: http.MethodGet, Path: "/api/v1/business-sets", Tag: "BusinessSet", Summary: "List business sets", Response: typ[ListEnvelope[types.BusinessSet]]()},
		{Method: http.MethodGet, Path: "/api/v1/business-sets/:id", Tag: "BusinessSet", Summary: "Get business set detail", Response: typ[SuccessDataEnvelope[types.BusinessSet]]()},
		{Method: http.MethodPut, Path: "/api/v1/business-sets/:id", Tag: "BusinessSet", Summary: "Update business set", RequestBody: typ[types.UpdateBusinessSetRequest](), Response: typ[SuccessDataEnvelope[types.BusinessSet]]()},
		{Method: http.MethodDelete, Path: "/api/v1/business-sets/:id", Tag: "BusinessSet", Summary: "Delete business set", Response: typ[MessagePayload]()},
		{Method: http.MethodPost, Path: "/api/v1/business-sets/:id/members", Tag: "BusinessSet", Summary: "Add business to business set", RequestBody: typ[types.AddBusinessToSetRequest](), Response: typ[MessagePayload]()},
		{Method: http.MethodGet, Path: "/api/v1/business-sets/:id/members", Tag: "BusinessSet", Summary: "List member businesses in set", Response: typ[CodeEnvelope[[]types.Business]]()},
		{Method: http.MethodDelete, Path: "/api/v1/business-sets/:id/members/:business_id", Tag: "BusinessSet", Summary: "Remove business from business set", Response: typ[MessagePayload]()},

		// Cloud Areas
		{Method: http.MethodPost, Path: "/api/v1/cloud-areas", Tag: "CloudArea", Summary: "Create cloud area", RequestBody: typ[types.CreateCloudAreaRequest](), Response: typ[types.CloudArea](), ResponseStatus: http.StatusCreated},
		{Method: http.MethodGet, Path: "/api/v1/cloud-areas", Tag: "CloudArea", Summary: "List cloud areas", Response: typ[ListEnvelope[types.CloudArea]]()},
		{Method: http.MethodGet, Path: "/api/v1/cloud-areas/default", Tag: "CloudArea", Summary: "Get default cloud area", Response: typ[types.CloudArea]()},
		{Method: http.MethodGet, Path: "/api/v1/cloud-areas/:id", Tag: "CloudArea", Summary: "Get cloud area detail", Response: typ[types.CloudArea]()},
		{Method: http.MethodPut, Path: "/api/v1/cloud-areas/:id", Tag: "CloudArea", Summary: "Update cloud area", RequestBody: typ[types.UpdateCloudAreaRequest](), Response: typ[types.CloudArea]()},
		{Method: http.MethodDelete, Path: "/api/v1/cloud-areas/:id", Tag: "CloudArea", Summary: "Delete cloud area", Response: typ[MessagePayload]()},

		// Hosts
		{Method: http.MethodPost, Path: "/api/v1/hosts", Tag: "Host", Summary: "Create host", RequestBody: typ[types.CreateHostRequest](), Response: typ[types.Host](), ResponseStatus: http.StatusCreated},
		{Method: http.MethodPost, Path: "/api/v1/hosts/batch", Tag: "Host", Summary: "Batch import hosts", RequestBody: typ[types.BatchImportHostsRequest](), Response: typ[CodeEnvelope[types.BatchImportResult]]()},
		{Method: http.MethodGet, Path: "/api/v1/hosts", Tag: "Host", Summary: "List hosts within authorized business/pool scope", Response: typ[ListEnvelope[types.Host]]()},
		{Method: http.MethodGet, Path: "/api/v1/hosts/statistics", Tag: "Host", Summary: "Host dimension statistics", Response: typ[CodeEnvelope[types.HostStatistics]]()},
		{Method: http.MethodGet, Path: "/api/v1/hosts/display/:display_id", Tag: "Host", Summary: "Get host detail with placements by display ID", Response: typ[CodeEnvelope[types.HostDetail]]()},
		{Method: http.MethodGet, Path: "/api/v1/hosts/:id", Tag: "Host", Summary: "Get host by UUID", Response: typ[types.Host]()},
		{Method: http.MethodPut, Path: "/api/v1/hosts/:id", Tag: "Host", Summary: "Update host", RequestBody: typ[types.UpdateHostRequest](), Response: typ[types.Host]()},
		{Method: http.MethodPut, Path: "/api/v1/hosts/:id/custom-fields", Tag: "Host", Summary: "Update host custom fields", RequestBody: typ[types.UpdateHostCustomFieldsRequest](), Response: typ[types.Host]()},
		{Method: http.MethodDelete, Path: "/api/v1/hosts/:id", Tag: "Host", Summary: "Delete host", Response: typ[MessagePayload]()},

		// Model Groups & Dynamic Models (Unified B-set Meta-Model)
		{Method: http.MethodGet, Path: "/api/v1/model-groups", Tag: "Model", Summary: "List model groups", Response: typ[CodeEnvelope[[]types.ModelGroup]]()},
		{Method: http.MethodPost, Path: "/api/v1/model-groups", Tag: "Model", Summary: "Create model group", RequestBody: typ[types.CreateModelGroupRequest](), Response: typ[CodeEnvelope[types.ModelGroup]](), ResponseStatus: http.StatusCreated},

		{Method: http.MethodPost, Path: "/api/v1/dynamic-models", Tag: "Model", Summary: "Create dynamic model", RequestBody: typ[handlers.CreateModelRequest](), Response: typ[CodeEnvelope[types.DynamicModel]](), ResponseStatus: http.StatusCreated},
		{Method: http.MethodGet, Path: "/api/v1/dynamic-models", Tag: "Model", Summary: "List dynamic models", Response: typ[CodeEnvelope[[]types.DynamicModel]]()},
		{Method: http.MethodGet, Path: "/api/v1/dynamic-models/:uid", Tag: "Model", Summary: "Get dynamic model detail", Response: typ[CodeEnvelope[types.DynamicModel]]()},
		{Method: http.MethodPut, Path: "/api/v1/dynamic-models/:uid", Tag: "Model", Summary: "Update dynamic model", RequestBody: typ[handlers.CreateModelRequest](), Response: typ[CodeEnvelope[MessagePayload]]()},
		{Method: http.MethodDelete, Path: "/api/v1/dynamic-models/:uid", Tag: "Model", Summary: "Delete dynamic model", Response: typ[CodeEnvelope[MessagePayload]]()},

		{Method: http.MethodPost, Path: "/api/v1/dynamic-models/:uid/attributes", Tag: "Model", Summary: "Create dynamic model attribute", RequestBody: typ[handlers.CreateAttributeRequest](), Response: typ[CodeEnvelope[types.DynamicAttribute]](), ResponseStatus: http.StatusCreated},
		{Method: http.MethodGet, Path: "/api/v1/dynamic-models/:uid/attributes", Tag: "Model", Summary: "List dynamic model attributes", Response: typ[CodeEnvelope[[]types.DynamicAttribute]]()},
		{Method: http.MethodPut, Path: "/api/v1/dynamic-models/:uid/attributes/:field_uid", Tag: "Model", Summary: "Update dynamic model attribute", RequestBody: typ[handlers.CreateAttributeRequest](), Response: typ[CodeEnvelope[MessagePayload]]()},
		{Method: http.MethodDelete, Path: "/api/v1/dynamic-models/:uid/attributes/:field_uid", Tag: "Model", Summary: "Delete dynamic model attribute", Response: typ[CodeEnvelope[MessagePayload]]()},
		{Method: http.MethodGet, Path: "/api/v1/dynamic-models/:uid/schema", Tag: "Model", Summary: "Get aggregated model schema contract", Response: typ[CodeEnvelope[types.AggregateSchemaContract]]()},
		{Method: http.MethodGet, Path: "/api/v1/dynamic-models/:uid/form-schema", Tag: "Model", Summary: "Get form schema for model", Response: typ[CodeEnvelope[types.AggregateSchemaContract]]()},

		{Method: http.MethodGet, Path: "/api/v1/dynamic-models/:uid/associations", Tag: "ModelRelation", Summary: "List model associations", Response: typ[CodeEnvelope[map[string]any]]()},
		{Method: http.MethodPost, Path: "/api/v1/dynamic-models/:uid/associations", Tag: "ModelRelation", Summary: "Create model association", RequestBody: typ[handlers.CreateModelAssociationRequest](), Response: typ[CodeEnvelope[types.DynamicModelAssociation]](), ResponseStatus: http.StatusCreated},
		{Method: http.MethodPut, Path: "/api/v1/dynamic-models/:uid/associations/:id", Tag: "ModelRelation", Summary: "Update model association", RequestBody: typ[handlers.UpdateModelAssociationRequest](), Response: typ[CodeEnvelope[types.DynamicModelAssociation]]()},
		{Method: http.MethodDelete, Path: "/api/v1/dynamic-models/:uid/associations/:id", Tag: "ModelRelation", Summary: "Delete model association", Response: typ[CodeEnvelope[MessagePayload]]()},
		{Method: http.MethodGet, Path: "/api/v1/dynamic-models/:uid/available-relations", Tag: "ModelRelation", Summary: "Get available relations for model", Response: typ[CodeEnvelope[map[string]any]]()},
		{Method: http.MethodGet, Path: "/api/v1/dynamic-models/:uid/relation-capabilities", Tag: "ModelRelation", Summary: "Get model relation capabilities", Response: typ[CodeEnvelope[types.AggregateRelationCapabilities]]()},

		{Method: http.MethodGet, Path: "/api/v1/dynamic-models/:uid/unique-rules", Tag: "ModelUniqueRule", Summary: "List model unique rules", Response: typ[CodeEnvelope[map[string]any]]()},
		{Method: http.MethodPost, Path: "/api/v1/dynamic-models/:uid/unique-rules", Tag: "ModelUniqueRule", Summary: "Create model unique rule", RequestBody: typ[handlers.CreateUniqueRuleRequest](), Response: typ[CodeEnvelope[types.UniqueRuleDetail]](), ResponseStatus: http.StatusCreated},
		{Method: http.MethodPut, Path: "/api/v1/dynamic-models/:uid/unique-rules/:id", Tag: "ModelUniqueRule", Summary: "Update model unique rule", RequestBody: typ[handlers.UpdateUniqueRuleRequest](), Response: typ[CodeEnvelope[types.UniqueRuleDetail]]()},
		{Method: http.MethodDelete, Path: "/api/v1/dynamic-models/:uid/unique-rules/:id", Tag: "ModelUniqueRule", Summary: "Delete model unique rule", Response: typ[CodeEnvelope[MessagePayload]]()},
		{Method: http.MethodPost, Path: "/api/v1/dynamic-models/:uid/validate-unique", Tag: "ModelUniqueRule", Summary: "Validate instance uniqueness", RequestBody: typ[handlers.ValidateUniqueRequest](), Response: typ[CodeEnvelope[map[string]any]]()},

		{Method: http.MethodPost, Path: "/api/v1/dynamic-models/:uid/instances", Tag: "Instance", Summary: "Create or update dynamic model instance", RequestBody: typ[handlers.UpsertInstanceRequest](), Response: typ[CodeEnvelope[UpsertInstanceResult]](), ResponseStatus: http.StatusCreated},
		{Method: http.MethodGet, Path: "/api/v1/dynamic-models/:uid/instances", Tag: "Instance", Summary: "List dynamic model instances", Response: typ[ListEnvelope[types.Resource]]()},
		{Method: http.MethodGet, Path: "/api/v1/dynamic-models/:uid/instances/:id", Tag: "Instance", Summary: "Get dynamic model instance view", Response: typ[CodeEnvelope[types.DynamicModelInstanceView]]()},
		{Method: http.MethodDelete, Path: "/api/v1/dynamic-models/:uid/instances/:id", Tag: "Instance", Summary: "Delete dynamic model instance", Response: typ[CodeEnvelope[MessagePayload]]()},
		{Method: http.MethodGet, Path: "/api/v1/dynamic-models/:uid/instances/:id/relation-capabilities", Tag: "Instance", Summary: "Get instance relation capabilities", Response: typ[CodeEnvelope[types.AggregateRelationCapabilities]]()},
		{Method: http.MethodGet, Path: "/api/v1/dynamic-models/:uid/instances/:id/relations", Tag: "Instance", Summary: "List instance relations", Response: typ[CodeEnvelope[map[string]any]]()},
		{Method: http.MethodGet, Path: "/api/v1/dynamic-models/:uid/instances/:id/topology", Tag: "Instance", Summary: "Get instance relation topology graph", Response: typ[CodeEnvelope[types.InstanceTopologyGraph]]()},
		{Method: http.MethodGet, Path: "/api/v1/dynamic-models/:uid/instances/:id/impact", Tag: "GraphImpact", Summary: "Cycle-safe business-scoped Layer-1 impact analysis", Response: typ[CodeEnvelope[types.ImpactAnalysisResult]]()},
		{Method: http.MethodPost, Path: "/api/v1/dynamic-models/:uid/instances/:id/observed-state", Tag: "Drift", Summary: "Report collector-observed actual state and reconcile against desired configs", RequestBody: typ[types.ReportObservedStateRequest](), Response: typ[CodeEnvelope[types.DiscoveryReportResult]]()},
		{Method: http.MethodGet, Path: "/api/v1/dynamic-models/:uid/instances/:id/history", Tag: "Instance", Summary: "Get instance change history", Response: typ[ListEnvelope[types.ResourceHistoryView]]()},

		// P3 Discovery, Drift Reconciliation & Event Stream
		{Method: http.MethodPost, Path: "/api/v1/discovery/report", Tag: "Drift", Summary: "Idempotent discovery report keyed by (model_uid, external_key)", RequestBody: typ[types.DiscoveryReportRequest](), Response: typ[CodeEnvelope[types.DiscoveryReportResult]]()},
		{Method: http.MethodGet, Path: "/api/v1/drift", Tag: "Drift", Summary: "List desired-vs-actual resource configuration drift within authorized scope", Response: typ[ListEnvelope[types.ResourceDriftItem]]()},
		{Method: http.MethodGet, Path: "/api/v1/events", Tag: "EventStream", Summary: "Query append-only CMDB domain event stream with cursor pagination", Response: typ[CodeEnvelope[types.EventStreamResponse]]()},

		{Method: http.MethodGet, Path: "/api/v1/dynamic-models/:uid/template", Tag: "ImportExport", Summary: "Download Excel import template", ContentType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
		{Method: http.MethodGet, Path: "/api/v1/dynamic-models/:uid/template-info", Tag: "ImportExport", Summary: "Get template metadata", Response: typ[CodeEnvelope[map[string]any]]()},
		{Method: http.MethodPost, Path: "/api/v1/dynamic-models/:uid/import", Tag: "ImportExport", Summary: "Import instances from Excel", Response: typ[CodeEnvelope[map[string]any]]()},
		{Method: http.MethodPost, Path: "/api/v1/dynamic-models/:uid/validate-template", Tag: "ImportExport", Summary: "Validate Excel template", Response: typ[CodeEnvelope[map[string]any]]()},
		{Method: http.MethodGet, Path: "/api/v1/dynamic-models/:uid/export", Tag: "ImportExport", Summary: "Export instances to Excel", ContentType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
		{Method: http.MethodGet, Path: "/api/v1/dynamic-models/:uid/import-guide", Tag: "ImportExport", Summary: "Download Markdown import guide", ContentType: "text/markdown"},

		{Method: http.MethodGet, Path: "/api/v1/association-types", Tag: "ModelRelation", Summary: "List association types", Response: typ[CodeEnvelope[map[string]any]]()},
		{Method: http.MethodPost, Path: "/api/v1/association-types", Tag: "ModelRelation", Summary: "Create association type", RequestBody: typ[handlers.CreateAssociationTypeRequest](), Response: typ[CodeEnvelope[types.AssociationType]](), ResponseStatus: http.StatusCreated},
		{Method: http.MethodPut, Path: "/api/v1/association-types/:uid", Tag: "ModelRelation", Summary: "Update association type", RequestBody: typ[handlers.UpdateAssociationTypeRequest](), Response: typ[CodeEnvelope[types.AssociationType]]()},
		{Method: http.MethodDelete, Path: "/api/v1/association-types/:uid", Tag: "ModelRelation", Summary: "Delete association type", Response: typ[CodeEnvelope[MessagePayload]]()},
		{Method: http.MethodPost, Path: "/api/v1/dynamic-models/relations", Tag: "ModelRelation", Summary: "Create instance relation", RequestBody: typ[handlers.CreateRelationRequest](), Response: typ[CodeEnvelope[MessagePayload]](), ResponseStatus: http.StatusCreated},
		{Method: http.MethodDelete, Path: "/api/v1/dynamic-models/relations/:id", Tag: "ModelRelation", Summary: "Delete instance relation", Response: typ[CodeEnvelope[MessagePayload]]()},

		// Aggregate Instances
		{Method: http.MethodGet, Path: "/api/v1/instances", Tag: "Instance", Summary: "List aggregated instances across models", Response: typ[ListEnvelope[types.AggregateInstanceView]]()},
		{Method: http.MethodGet, Path: "/api/v1/instances/statistics", Tag: "Instance", Summary: "Instance count statistics by model", Response: typ[CodeEnvelope[types.InstanceStatistics]]()},
		{Method: http.MethodGet, Path: "/api/v1/instances/:instanceKey/relation-capabilities", Tag: "Instance", Summary: "Get relation capabilities by instance key", Response: typ[CodeEnvelope[types.AggregateRelationCapabilities]]()},
		{Method: http.MethodGet, Path: "/api/v1/instances/:instanceKey", Tag: "Instance", Summary: "Get aggregated instance view by instance key", Response: typ[CodeEnvelope[types.AggregateInstanceView]]()},

		// Topology
		{Method: http.MethodGet, Path: "/api/v1/topology/tree", Tag: "Topology", Summary: "Get business topology tree", Response: typ[CodeEnvelope[[]types.TopologyTreeNode]]()},
		{Method: http.MethodGet, Path: "/api/v1/topology/nodes/:id", Tag: "Topology", Summary: "Get topology node detail", Response: typ[CodeEnvelope[types.AggregateTopologyNode]]()},
		{Method: http.MethodGet, Path: "/api/v1/topology/nodes/:id/hosts", Tag: "Topology", Summary: "List hosts under topology node", Response: typ[CodeEnvelope[types.AggregateTopologyHostsResponse]]()},
		{Method: http.MethodGet, Path: "/api/v1/topology/node-children/:type/:id", Tag: "Topology", Summary: "List immediate children of topology node", Response: typ[CodeEnvelope[[]types.TopologyTreeNode]]()},
		{Method: http.MethodGet, Path: "/api/v1/topology/statistics", Tag: "Topology", Summary: "Get topology statistics", Response: typ[CodeEnvelope[types.TopologyStatistics]]()},

		{Method: http.MethodPost, Path: "/api/v1/topology/sets", Tag: "Topology", Summary: "Create set", RequestBody: typ[types.CreateSetRequest](), Response: typ[CodeEnvelope[types.Set]](), ResponseStatus: http.StatusCreated},
		{Method: http.MethodGet, Path: "/api/v1/topology/sets", Tag: "Topology", Summary: "List sets for a business", Response: typ[CodeEnvelope[[]types.Set]]()},
		{Method: http.MethodGet, Path: "/api/v1/topology/sets/:id", Tag: "Topology", Summary: "Get set detail", Response: typ[CodeEnvelope[types.Set]]()},
		{Method: http.MethodPut, Path: "/api/v1/topology/sets/:id", Tag: "Topology", Summary: "Update set", RequestBody: typ[types.UpdateSetRequest](), Response: typ[CodeEnvelope[types.Set]]()},
		{Method: http.MethodDelete, Path: "/api/v1/topology/sets/:id", Tag: "Topology", Summary: "Delete set", Response: typ[CodeEnvelope[MessagePayload]]()},
		{Method: http.MethodPost, Path: "/api/v1/topology/sets/:id/move", Tag: "Topology", Summary: "Move set to another business", RequestBody: typ[MoveSetRequest](), Response: typ[CodeEnvelope[MessagePayload]]()},

		{Method: http.MethodPost, Path: "/api/v1/topology/modules", Tag: "Topology", Summary: "Create module", RequestBody: typ[types.CreateModuleRequest](), Response: typ[CodeEnvelope[types.Module]](), ResponseStatus: http.StatusCreated},
		{Method: http.MethodGet, Path: "/api/v1/topology/modules", Tag: "Topology", Summary: "List modules for a set or business", Response: typ[CodeEnvelope[[]types.Module]]()},
		{Method: http.MethodGet, Path: "/api/v1/topology/modules/:id", Tag: "Topology", Summary: "Get module detail", Response: typ[CodeEnvelope[types.Module]]()},
		{Method: http.MethodPut, Path: "/api/v1/topology/modules/:id", Tag: "Topology", Summary: "Update module", RequestBody: typ[types.UpdateModuleRequest](), Response: typ[CodeEnvelope[types.Module]]()},
		{Method: http.MethodDelete, Path: "/api/v1/topology/modules/:id", Tag: "Topology", Summary: "Delete module", Response: typ[CodeEnvelope[MessagePayload]]()},
		{Method: http.MethodPost, Path: "/api/v1/topology/modules/:id/move", Tag: "Topology", Summary: "Move module to another set", RequestBody: typ[MoveModuleRequest](), Response: typ[CodeEnvelope[MessagePayload]]()},
		{Method: http.MethodGet, Path: "/api/v1/topology/modules/:id/hosts", Tag: "Topology", Summary: "List hosts in module", Response: typ[ListEnvelope[types.Host]]()},

		{Method: http.MethodPost, Path: "/api/v1/topology/hosts/transfer", Tag: "Topology", Summary: "Transfer hosts between modules", RequestBody: typ[types.TransferHostsRequest](), Response: typ[CodeEnvelope[types.BatchOperationResult]]()},
		{Method: http.MethodPost, Path: "/api/v1/topology/hosts/transfer-to-pool", Tag: "Topology", Summary: "Transfer hosts back to resource pool", RequestBody: typ[TransferHostsToPoolRequest](), Response: typ[CodeEnvelope[types.BatchOperationResult]]()},
		{Method: http.MethodPost, Path: "/api/v1/topology/businesses/:id/initialize", Tag: "Topology", Summary: "Initialize default idle pool topology for business", Response: typ[CodeEnvelope[MessagePayload]]()},

		// Mainline
		{Method: http.MethodGet, Path: "/api/v1/mainline/models", Tag: "Mainline", Summary: "List mainline models", Response: typ[CodeEnvelope[[]types.MainlineModelResponse]]()},
		{Method: http.MethodPost, Path: "/api/v1/mainline/models", Tag: "Mainline", Summary: "Create mainline model", RequestBody: typ[types.CreateMainlineModelRequest](), Response: typ[CodeEnvelope[types.MainlineModelResponse]](), ResponseStatus: http.StatusCreated},
		{Method: http.MethodPut, Path: "/api/v1/mainline/models/:uid", Tag: "Mainline", Summary: "Update mainline model", RequestBody: typ[types.UpdateMainlineModelRequest](), Response: typ[CodeEnvelope[types.MainlineModelResponse]]()},
		{Method: http.MethodGet, Path: "/api/v1/mainline/tree", Tag: "Mainline", Summary: "Get mainline topology tree", Response: typ[CodeEnvelope[[]types.TopologyTreeNode]]()},
		{Method: http.MethodGet, Path: "/api/v1/mainline/settings/topology", Tag: "Mainline", Summary: "Get topology settings", Response: typ[CodeEnvelope[types.TopologySettingsResponse]]()},
		{Method: http.MethodPost, Path: "/api/v1/mainline/nodes", Tag: "Mainline", Summary: "Create mainline node", RequestBody: typ[types.CreateMainlineNodeRequest](), Response: typ[CodeEnvelope[types.MainlineInstance]](), ResponseStatus: http.StatusCreated},
		{Method: http.MethodPut, Path: "/api/v1/mainline/nodes/:model_uid/:ref_id", Tag: "Mainline", Summary: "Update mainline node", RequestBody: typ[types.UpdateMainlineNodeRequest](), Response: typ[CodeEnvelope[types.MainlineInstance]]()},
		{Method: http.MethodDelete, Path: "/api/v1/mainline/nodes/:model_uid/:ref_id", Tag: "Mainline", Summary: "Delete mainline node", Response: typ[CodeEnvelope[MessagePayload]]()},
		{Method: http.MethodPost, Path: "/api/v1/mainline/nodes/:model_uid/:ref_id/move", Tag: "Mainline", Summary: "Move mainline node", RequestBody: typ[types.MoveMainlineNodeRequest](), Response: typ[CodeEnvelope[types.MainlineInstance]]()},

		// Processes & Process Templates
		{Method: http.MethodPost, Path: "/api/v1/process-templates", Tag: "Process", Summary: "Create process template", RequestBody: typ[types.CreateProcessTemplateRequest](), Response: typ[CodeEnvelope[types.ProcessTemplate]](), ResponseStatus: http.StatusCreated},
		{Method: http.MethodGet, Path: "/api/v1/process-templates", Tag: "Process", Summary: "List process templates for a business", Response: typ[CodeEnvelope[[]types.ProcessTemplate]]()},
		{Method: http.MethodGet, Path: "/api/v1/process-templates/:id", Tag: "Process", Summary: "Get process template detail", Response: typ[CodeEnvelope[types.ProcessTemplate]]()},
		{Method: http.MethodPut, Path: "/api/v1/process-templates/:id", Tag: "Process", Summary: "Update process template", RequestBody: typ[types.UpdateProcessTemplateRequest](), Response: typ[CodeEnvelope[types.ProcessTemplate]]()},
		{Method: http.MethodDelete, Path: "/api/v1/process-templates/:id", Tag: "Process", Summary: "Delete process template", Response: typ[CodeEnvelope[MessagePayload]]()},

		{Method: http.MethodPost, Path: "/api/v1/processes", Tag: "Process", Summary: "Create process instance", RequestBody: typ[types.CreateProcessRequest](), Response: typ[CodeEnvelope[types.Process]](), ResponseStatus: http.StatusCreated},
		{Method: http.MethodGet, Path: "/api/v1/processes", Tag: "Process", Summary: "List process instances", Response: typ[ListEnvelope[types.Process]]()},
		{Method: http.MethodPost, Path: "/api/v1/processes/batch", Tag: "Process", Summary: "Batch create process instances", RequestBody: typ[types.BatchCreateProcessRequest](), Response: typ[CodeEnvelope[types.BatchOperationResult]]()},
		{Method: http.MethodGet, Path: "/api/v1/processes/:id", Tag: "Process", Summary: "Get process instance", Response: typ[CodeEnvelope[types.Process]]()},
		{Method: http.MethodPut, Path: "/api/v1/processes/:id", Tag: "Process", Summary: "Update process instance", RequestBody: typ[types.UpdateProcessRequest](), Response: typ[CodeEnvelope[types.Process]]()},
		{Method: http.MethodDelete, Path: "/api/v1/processes/:id", Tag: "Process", Summary: "Delete process instance", Response: typ[CodeEnvelope[MessagePayload]]()},
		{Method: http.MethodPost, Path: "/api/v1/processes/:id/status", Tag: "Process", Summary: "Report process runtime status", RequestBody: typ[types.ProcessStatus](), Response: typ[CodeEnvelope[MessagePayload]]()},
		{Method: http.MethodGet, Path: "/api/v1/hosts/:id/processes", Tag: "Process", Summary: "List processes with status on a host", Response: typ[CodeEnvelope[[]types.ProcessWithStatus]]()},
		{Method: http.MethodGet, Path: "/api/v1/modules/:id/process-summary", Tag: "Process", Summary: "Get process status summary for a module", Response: typ[CodeEnvelope[map[string]int]]()},

		// Service Templates, Set Templates & Service Categories
		{Method: http.MethodPost, Path: "/api/v1/service-templates", Tag: "Template", Summary: "Create service template", RequestBody: typ[types.CreateServiceTemplateRequest](), Response: typ[CodeEnvelope[types.ServiceTemplate]](), ResponseStatus: http.StatusCreated},
		{Method: http.MethodGet, Path: "/api/v1/service-templates", Tag: "Template", Summary: "List service templates", Response: typ[CodeEnvelope[[]types.ServiceTemplateWithStats]]()},
		{Method: http.MethodGet, Path: "/api/v1/service-templates/:id", Tag: "Template", Summary: "Get service template detail", Response: typ[CodeEnvelope[types.ServiceTemplateWithStats]]()},
		{Method: http.MethodPut, Path: "/api/v1/service-templates/:id", Tag: "Template", Summary: "Update service template", RequestBody: typ[types.UpdateServiceTemplateRequest](), Response: typ[CodeEnvelope[types.ServiceTemplate]]()},
		{Method: http.MethodDelete, Path: "/api/v1/service-templates/:id", Tag: "Template", Summary: "Delete service template", Response: typ[CodeEnvelope[MessagePayload]]()},
		{Method: http.MethodPost, Path: "/api/v1/service-templates/:id/process-templates", Tag: "Template", Summary: "Attach process template to service template", RequestBody: typ[types.AddProcessToServiceTemplateRequest](), Response: typ[CodeEnvelope[MessagePayload]]()},
		{Method: http.MethodDelete, Path: "/api/v1/service-templates/:id/process-templates/:ptid", Tag: "Template", Summary: "Detach process template from service template", Response: typ[CodeEnvelope[MessagePayload]]()},
		{Method: http.MethodPost, Path: "/api/v1/service-templates/:id/create-module", Tag: "Template", Summary: "Create module from service template", RequestBody: typ[types.CreateModuleFromTemplateRequest](), Response: typ[CodeEnvelope[types.Module]](), ResponseStatus: http.StatusCreated},
		{Method: http.MethodPost, Path: "/api/v1/service-templates/:id/sync", Tag: "Template", Summary: "Sync modules with service template", RequestBody: typ[types.SyncModulesRequest](), Response: typ[CodeEnvelope[types.BatchOperationResult]]()},

		{Method: http.MethodPost, Path: "/api/v1/set-templates", Tag: "Template", Summary: "Create set template", RequestBody: typ[types.CreateSetTemplateRequest](), Response: typ[CodeEnvelope[types.SetTemplate]](), ResponseStatus: http.StatusCreated},
		{Method: http.MethodGet, Path: "/api/v1/set-templates", Tag: "Template", Summary: "List set templates", Response: typ[CodeEnvelope[[]types.SetTemplate]]()},
		{Method: http.MethodGet, Path: "/api/v1/set-templates/:id", Tag: "Template", Summary: "Get set template detail", Response: typ[CodeEnvelope[types.SetTemplate]]()},
		{Method: http.MethodDelete, Path: "/api/v1/set-templates/:id", Tag: "Template", Summary: "Delete set template", Response: typ[CodeEnvelope[MessagePayload]]()},
		{Method: http.MethodPost, Path: "/api/v1/set-templates/:id/create-set", Tag: "Template", Summary: "Create set from set template", RequestBody: typ[types.CreateSetFromTemplateRequest](), Response: typ[CodeEnvelope[types.Set]](), ResponseStatus: http.StatusCreated},

		{Method: http.MethodGet, Path: "/api/v1/service-categories", Tag: "Template", Summary: "List service categories", Response: typ[CodeEnvelope[[]types.ServiceCategory]]()},

		// Resource Pool
		{Method: http.MethodPost, Path: "/api/v1/resource-pool/directories", Tag: "ResourcePool", Summary: "Create resource pool directory", RequestBody: typ[types.CreateResourceDirectoryRequest](), Response: typ[CodeEnvelope[types.ResourceDirectory]](), ResponseStatus: http.StatusCreated},
		{Method: http.MethodGet, Path: "/api/v1/resource-pool/directories", Tag: "ResourcePool", Summary: "List resource pool directories", Response: typ[CodeEnvelope[[]types.ResourceDirectory]]()},
		{Method: http.MethodGet, Path: "/api/v1/resource-pool/directories/tree", Tag: "ResourcePool", Summary: "Get resource pool directory tree", Response: typ[CodeEnvelope[[]types.ResourceDirectoryTree]]()},
		{Method: http.MethodGet, Path: "/api/v1/resource-pool/directories/:id", Tag: "ResourcePool", Summary: "Get resource pool directory detail", Response: typ[CodeEnvelope[types.ResourceDirectory]]()},
		{Method: http.MethodPut, Path: "/api/v1/resource-pool/directories/:id", Tag: "ResourcePool", Summary: "Update resource pool directory", RequestBody: typ[types.UpdateResourceDirectoryRequest](), Response: typ[CodeEnvelope[types.ResourceDirectory]]()},
		{Method: http.MethodDelete, Path: "/api/v1/resource-pool/directories/:id", Tag: "ResourcePool", Summary: "Delete resource pool directory", Response: typ[CodeEnvelope[MessagePayload]]()},
		{Method: http.MethodPost, Path: "/api/v1/resource-pool/directories/:id/move", Tag: "ResourcePool", Summary: "Move resource pool directory", RequestBody: typ[types.MoveResourceDirectoryRequest](), Response: typ[CodeEnvelope[MessagePayload]]()},

		{Method: http.MethodGet, Path: "/api/v1/resource-pool/hosts", Tag: "ResourcePool", Summary: "List hosts in resource pool", Response: typ[ListEnvelope[types.AggregateResourcePoolHost]]()},
		{Method: http.MethodGet, Path: "/api/v1/resource-pool/hosts/:id/lifecycle", Tag: "ResourcePool", Summary: "Get host resource pool lifecycle view", Response: typ[CodeEnvelope[types.ResourcePoolHostLifecycle]]()},
		{Method: http.MethodPost, Path: "/api/v1/resource-pool/hosts/import", Tag: "ResourcePool", Summary: "Import hosts into resource pool directory", RequestBody: typ[types.ImportHostsToPoolRequest](), Response: typ[CodeEnvelope[types.ResourcePoolLifecycleResult]]()},
		{Method: http.MethodPost, Path: "/api/v1/resource-pool/hosts/move", Tag: "ResourcePool", Summary: "Move hosts between pool directories", RequestBody: typ[types.MoveHostsInPoolRequest](), Response: typ[CodeEnvelope[types.ResourcePoolLifecycleResult]]()},
		{Method: http.MethodPost, Path: "/api/v1/resource-pool/hosts/allocate", Tag: "ResourcePool", Summary: "Allocate resource pool hosts to a business module", RequestBody: typ[types.AllocateHostsRequest](), Response: typ[CodeEnvelope[types.ResourcePoolLifecycleResult]]()},
		{Method: http.MethodPost, Path: "/api/v1/resource-pool/hosts/reclaim", Tag: "ResourcePool", Summary: "Reclaim business hosts back to resource pool", RequestBody: typ[types.ReclaimHostsRequest](), Response: typ[CodeEnvelope[types.ResourcePoolLifecycleResult]]()},
		{Method: http.MethodGet, Path: "/api/v1/resource-pool/statistics", Tag: "ResourcePool", Summary: "Get resource pool statistics", Response: typ[CodeEnvelope[types.ResourcePoolStatistics]]()},

		// Dynamic Groups
		{Method: http.MethodGet, Path: "/api/v1/businesses/:id/dynamic-groups", Tag: "DynamicGroup", Summary: "List dynamic groups for a business", Response: typ[CodeEnvelope[[]types.DynamicGroupDetail]]()},
		{Method: http.MethodPost, Path: "/api/v1/businesses/:id/dynamic-groups", Tag: "DynamicGroup", Summary: "Create dynamic group", RequestBody: typ[types.DynamicGroupDetail](), Response: typ[CodeEnvelope[types.DynamicGroupDetail]](), ResponseStatus: http.StatusCreated},
		{Method: http.MethodGet, Path: "/api/v1/businesses/:id/dynamic-groups/meta", Tag: "DynamicGroup", Summary: "Get dynamic group condition metadata", Response: typ[CodeEnvelope[map[string]any]]()},
		{Method: http.MethodPost, Path: "/api/v1/businesses/:id/dynamic-groups/preview", Tag: "DynamicGroup", Summary: "Preview hosts matching dynamic group rules", RequestBody: typ[types.DynamicGroupDetail](), Response: typ[CodeEnvelope[[]types.DynamicGroupPreviewHost]]()},
		{Method: http.MethodGet, Path: "/api/v1/businesses/:id/dynamic-groups/:group_id", Tag: "DynamicGroup", Summary: "Get dynamic group detail", Response: typ[CodeEnvelope[types.DynamicGroupDetail]]()},
		{Method: http.MethodPut, Path: "/api/v1/businesses/:id/dynamic-groups/:group_id", Tag: "DynamicGroup", Summary: "Update dynamic group", RequestBody: typ[types.DynamicGroupDetail](), Response: typ[CodeEnvelope[types.DynamicGroupDetail]]()},
		{Method: http.MethodDelete, Path: "/api/v1/businesses/:id/dynamic-groups/:group_id", Tag: "DynamicGroup", Summary: "Delete dynamic group", Response: typ[CodeEnvelope[MessagePayload]]()},

		// Business Custom Fields
		{Method: http.MethodGet, Path: "/api/v1/businesses/:id/custom-fields", Tag: "CustomField", Summary: "List business custom field groups and fields", Response: typ[CodeEnvelope[[]types.BusinessCustomFieldGroupDetail]]()},
		{Method: http.MethodPost, Path: "/api/v1/businesses/:id/custom-field-groups", Tag: "CustomField", Summary: "Create custom field group", RequestBody: typ[types.BusinessCustomFieldGroupPayload](), Response: typ[CodeEnvelope[types.BusinessCustomFieldGroup]](), ResponseStatus: http.StatusCreated},
		{Method: http.MethodPut, Path: "/api/v1/businesses/:id/custom-field-groups/:group_id", Tag: "CustomField", Summary: "Update custom field group", RequestBody: typ[types.BusinessCustomFieldGroupPayload](), Response: typ[CodeEnvelope[types.BusinessCustomFieldGroup]]()},
		{Method: http.MethodDelete, Path: "/api/v1/businesses/:id/custom-field-groups/:group_id", Tag: "CustomField", Summary: "Delete custom field group", Response: typ[CodeEnvelope[MessagePayload]]()},
		{Method: http.MethodPost, Path: "/api/v1/businesses/:id/custom-fields", Tag: "CustomField", Summary: "Create custom field", RequestBody: typ[types.BusinessCustomFieldPayload](), Response: typ[CodeEnvelope[types.BusinessCustomField]](), ResponseStatus: http.StatusCreated},
		{Method: http.MethodPut, Path: "/api/v1/businesses/:id/custom-fields/:field_id", Tag: "CustomField", Summary: "Update custom field", RequestBody: typ[types.BusinessCustomFieldPayload](), Response: typ[CodeEnvelope[types.BusinessCustomField]]()},
		{Method: http.MethodDelete, Path: "/api/v1/businesses/:id/custom-fields/:field_id", Tag: "CustomField", Summary: "Delete custom field", Response: typ[CodeEnvelope[MessagePayload]]()},
		{Method: http.MethodGet, Path: "/api/v1/businesses/:id/form-schema/:object_type", Tag: "CustomField", Summary: "Get business custom form schema", Response: typ[CodeEnvelope[[]types.BusinessFormSchemaGroup]]()},

		// Audit
		{Method: http.MethodGet, Path: "/api/v1/audit", Tag: "Audit", Summary: "Query audit logs within authorized business scope", Response: typ[CodeEnvelope[AuditListData]]()},
		{Method: http.MethodGet, Path: "/api/v1/audit/:id", Tag: "Audit", Summary: "Get single audit log record by ID", Response: typ[CodeEnvelope[types.AuditLogEntry]]()},
	}
}

func routeKey(method, path string) string {
	return strings.ToUpper(method) + " " + path
}

// BuildSpec validates bidirectional coverage between live Gin routes and EndpointSpecs,
// then builds a deterministic OpenAPI 3.1.0 specification.
func BuildSpec(liveRoutes []RouteInfo) (*OpenAPISpec, error) {
	liveSet := make(map[string]RouteInfo)
	for _, r := range liveRoutes {
		if r.Path == "/mcp" || strings.HasPrefix(r.Path, "/mcp/") {
			continue
		}
		if r.Path == "/health" || strings.HasPrefix(r.Path, "/api/") {
			liveSet[routeKey(r.Method, r.Path)] = r
		}
	}

	specs := EndpointSpecs()
	specSet := make(map[string]EndpointSpec, len(specs))
	var duplicateSpecs []string
	for _, s := range specs {
		k := routeKey(s.Method, s.Path)
		if _, exists := specSet[k]; exists {
			duplicateSpecs = append(duplicateSpecs, k)
		}
		specSet[k] = s
	}
	if len(duplicateSpecs) > 0 {
		sort.Strings(duplicateSpecs)
		return nil, fmt.Errorf("duplicate contract specs: %s", strings.Join(duplicateSpecs, ", "))
	}

	var undocumented []string
	for k := range liveSet {
		if _, ok := specSet[k]; !ok {
			undocumented = append(undocumented, k)
		}
	}
	var stale []string
	for k := range specSet {
		if _, ok := liveSet[k]; !ok {
			stale = append(stale, k)
		}
	}
	if len(undocumented) > 0 || len(stale) > 0 {
		sort.Strings(undocumented)
		sort.Strings(stale)
		return nil, fmt.Errorf("contract/route mismatch: undocumented live routes=%v, stale spec routes=%v", undocumented, stale)
	}

	reg := NewSchemaRegistry()
	// Always register ErrorResponse for standard error payloads
	errRef := reg.RefFor(typ[ErrorResponse]())

	paths := make(map[string]map[string]*OpDoc)
	for _, s := range specs {
		openAPIPath, params := ginPathToOpenAPI(s.Path)
		if paths[openAPIPath] == nil {
			paths[openAPIPath] = make(map[string]*OpDoc)
		}

		status := s.ResponseStatus
		if status == 0 {
			status = http.StatusOK
		}
		contentType := s.ContentType
		if contentType == "" {
			contentType = "application/json"
		}

		op := &OpDoc{
			OperationID: buildOperationID(s.Method, s.Path),
			Tags:        []string{s.Tag},
			Summary:     s.Summary,
			Parameters:  params,
			Responses: map[string]ResponseDoc{
				fmt.Sprint(status): buildResponseDoc(reg, s.Response, contentType),
				"400": {
					Description: "Bad Request",
					Content:     map[string]MediaTypeDoc{"application/json": {Schema: errRef}},
				},
			},
		}
		if !s.Public {
			op.Security = []map[string][]string{{"BearerAuth": {}}}
			op.Responses["401"] = ResponseDoc{
				Description: "Unauthorized",
				Content:     map[string]MediaTypeDoc{"application/json": {Schema: errRef}},
			}
			op.Responses["403"] = ResponseDoc{
				Description: "Forbidden (insufficient role or business scope)",
				Content:     map[string]MediaTypeDoc{"application/json": {Schema: errRef}},
			}
		}
		if s.RequestBody != nil {
			op.RequestBody = &RequestBodyDoc{
				Required: true,
				Content: map[string]MediaTypeDoc{
					"application/json": {Schema: reg.RefFor(s.RequestBody)},
				},
			}
		}

		paths[openAPIPath][strings.ToLower(s.Method)] = op
	}

	return &OpenAPISpec{
		OpenAPI: "3.1.0",
		Info: OpenAPIInfo{
			Title:       "Wende CMDB API",
			Version:     "1.0.0-alpha",
			Description: "Canonical REST API contract generated directly from Go DTO types and live Gin routes.",
		},
		Servers: []OpenAPIServer{
			{URL: "http://localhost:8080", Description: "Local development server"},
		},
		Paths: paths,
		Components: OpenAPIComponents{
			SecuritySchemes: map[string]SecurityScheme{
				"BearerAuth": {
					Type:         "http",
					Scheme:       "bearer",
					BearerFormat: "JWT",
				},
			},
			Schemas: reg.schemas,
		},
	}, nil
}

func buildResponseDoc(reg *SchemaRegistry, respType reflect.Type, contentType string) ResponseDoc {
	if contentType != "application/json" {
		return ResponseDoc{
			Description: "Success",
			Content: map[string]MediaTypeDoc{
				contentType: {Schema: &Schema{Type: "string", Format: "binary"}},
			},
		}
	}
	return ResponseDoc{
		Description: "Success",
		Content: map[string]MediaTypeDoc{
			"application/json": {Schema: reg.RefFor(respType)},
		},
	}
}

func ginPathToOpenAPI(ginPath string) (string, []ParameterDoc) {
	segments := strings.Split(ginPath, "/")
	var params []ParameterDoc
	for i, seg := range segments {
		if strings.HasPrefix(seg, ":") {
			name := strings.TrimPrefix(seg, ":")
			segments[i] = "{" + name + "}"
			params = append(params, ParameterDoc{
				Name:     name,
				In:       "path",
				Required: true,
				Schema:   &Schema{Type: "string"},
			})
		}
	}
	return strings.Join(segments, "/"), params
}

func buildOperationID(method, ginPath string) string {
	var b strings.Builder
	b.WriteString(strings.ToLower(method))
	for _, seg := range strings.Split(ginPath, "/") {
		if seg == "" || seg == "api" || seg == "v1" {
			continue
		}
		isParam := strings.HasPrefix(seg, ":")
		clean := strings.TrimPrefix(seg, ":")
		if isParam {
			b.WriteString("By")
		}
		for _, part := range strings.FieldsFunc(clean, func(r rune) bool { return r == '-' || r == '_' }) {
			if len(part) == 0 {
				continue
			}
			b.WriteString(strings.ToUpper(part[:1]))
			b.WriteString(part[1:])
		}
	}
	return b.String()
}
