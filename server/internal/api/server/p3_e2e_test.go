package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/openwende/cmdb/server/internal/types"
)

func TestP3GraphImpactDriftEventsRESTAndMCPParity(t *testing.T) {
	srv, _ := setupIsolationSQLiteServer(t, Options{})
	h := srv.Handler()

	// Admin login
	loginRec := doJSONRequest(t, h, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"username": "admin",
		"password": "admin123456",
	})
	require.Equal(t, http.StatusOK, loginRec.Code, loginRec.Body.String())
	var adminLogin types.AuthLoginResponse
	require.NoError(t, json.Unmarshal(loginRec.Body.Bytes(), &adminLogin))
	adminTok := adminLogin.AccessToken

	// Create Biz A and Biz B
	createBiz := func(name, id string) uint64 {
		rec := doJSONRequest(t, h, http.MethodPost, "/api/v1/businesses", adminTok, map[string]any{
			"name": name, "identifier": id,
		})
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		var env struct {
			Data struct {
				ID uint64 `json:"id"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
		return env.Data.ID
	}
	bizA := createBiz("P3业务A", "p3-biz-a")
	bizB := createBiz("P3业务B", "p3-biz-b")

	// Create viewerA scoped to Biz A only
	createViewerRec := doJSONRequest(t, h, http.MethodPost, "/api/v1/auth/users", adminTok, map[string]any{
		"username":     "p3_viewer_a",
		"display_name": "P3 Viewer A",
		"password":     "viewerA123456",
		"role":         types.AuthRoleViewer,
		"business_ids": []uint64{bizA},
	})
	require.Equal(t, http.StatusCreated, createViewerRec.Code, createViewerRec.Body.String())
	var viewerUser types.AuthManagedUser
	require.NoError(t, json.Unmarshal(createViewerRec.Body.Bytes(), &viewerUser))
	viewerATok, err := srv.deps.jwtManager.IssueToken(viewerUser.ID, viewerUser.Username, []string{types.AuthRoleViewer})
	require.NoError(t, err)

	// Create models (app, redis) and model association app -depends_on-> redis
	require.Equal(t, http.StatusCreated, doJSONRequest(t, h, http.MethodPost, "/api/v1/dynamic-models", adminTok, map[string]any{
		"uid": "p3_redis", "name": "P3 Redis", "classification": "cache",
	}).Code)
	require.Equal(t, http.StatusCreated, doJSONRequest(t, h, http.MethodPost, "/api/v1/dynamic-models", adminTok, map[string]any{
		"uid": "p3_app", "name": "P3 App", "classification": "application",
	}).Code)
	require.Equal(t, http.StatusCreated, doJSONRequest(t, h, http.MethodPost, "/api/v1/dynamic-models/p3_app/associations", adminTok, map[string]any{
		"target_model_uid": "p3_redis",
		"association_uid":  types.AssocDependsOn,
		"mapping":          "N:N",
	}).Code)

	// Discover redisA (Biz A), appA (Biz A), appB (Biz B) via idempotent /api/v1/discovery/report
	discover := func(modelUID, key string, bizID uint64, cfg map[string]any) uint64 {
		rec := doJSONRequest(t, h, http.MethodPost, "/api/v1/discovery/report", adminTok, map[string]any{
			"model_uid":        modelUID,
			"external_key":     key,
			"business_id":      bizID,
			"observed_configs": cfg,
			"reported_by":      "k8s-collector",
			"auto_create":      true,
		})
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var env struct {
			Data types.DiscoveryReportResult `json:"data"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
		return env.Data.ResourceID
	}

	redisA := discover("p3_redis", "redis-a-01", bizA, map[string]any{"name": "redis-a", "maxmemory": "4gb"})
	appA := discover("p3_app", "app-a-01", bizA, map[string]any{"name": "order-api", "replicas": 3})
	appB := discover("p3_app", "app-b-01", bizB, map[string]any{"name": "secret-api", "replicas": 2})

	// Link appA -> redisA and appB -> redisA
	for _, src := range []uint64{appA, appB} {
		rec := doJSONRequest(t, h, http.MethodPost, "/api/v1/dynamic-models/relations", adminTok, map[string]any{
			"source_id":       src,
			"target_id":       redisA,
			"association_uid": types.AssocDependsOn,
		})
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	}

	// Report actual-state drift on appA (Biz A) and appB (Biz B)
	require.Equal(t, http.StatusOK, doJSONRequest(t, h, http.MethodPost, fmt.Sprintf("/api/v1/dynamic-models/p3_app/instances/%d/observed-state", appA), adminTok, map[string]any{
		"observed_configs": map[string]any{"name": "order-api", "replicas": 1},
		"reported_by":      "k8s-collector",
	}).Code)
	require.Equal(t, http.StatusOK, doJSONRequest(t, h, http.MethodPost, fmt.Sprintf("/api/v1/dynamic-models/p3_app/instances/%d/observed-state", appB), adminTok, map[string]any{
		"observed_configs": map[string]any{"name": "secret-api", "replicas": 5},
		"reported_by":      "k8s-collector",
	}).Code)

	// 1. Impact analysis parity (REST vs MCP) & ADR-5 isolation
	restImpactRec := doJSONRequest(t, h, http.MethodGet, fmt.Sprintf("/api/v1/dynamic-models/p3_redis/instances/%d/impact?direction=downstream", redisA), viewerATok, nil)
	require.Equal(t, http.StatusOK, restImpactRec.Code, restImpactRec.Body.String())
	require.Contains(t, restImpactRec.Body.String(), "order-api")
	require.NotContains(t, restImpactRec.Body.String(), "secret-api")

	mcpCode, mcpImpact, mcpErr := doMCPCall(t, h, viewerATok, "analyze_resource_impact", map[string]any{
		"model_uid":   "p3_redis",
		"resource_id": redisA,
		"direction":   "downstream",
	})
	require.Equal(t, http.StatusOK, mcpCode)
	require.False(t, mcpErr)
	impactedNodes := mcpImpact["impacted_nodes"].([]any)
	require.Len(t, impactedNodes, 1)
	require.Equal(t, "order-api", impactedNodes[0].(map[string]any)["name"])

	// 2. Drift list parity (REST vs MCP) & ADR-5 isolation
	restDriftRec := doJSONRequest(t, h, http.MethodGet, "/api/v1/drift?status=drifted", viewerATok, nil)
	require.Equal(t, http.StatusOK, restDriftRec.Code, restDriftRec.Body.String())
	require.Contains(t, restDriftRec.Body.String(), "order-api")
	require.NotContains(t, restDriftRec.Body.String(), "secret-api")

	mcpCode, mcpDrift, mcpErr := doMCPCall(t, h, viewerATok, "query_resource_drift", map[string]any{"status": "drifted"})
	require.Equal(t, http.StatusOK, mcpCode)
	require.False(t, mcpErr)
	require.EqualValues(t, 1, mcpDrift["total"])
	driftItems := mcpDrift["items"].([]any)
	require.Equal(t, "order-api", driftItems[0].(map[string]any)["name"])

	// 3. Event stream isolates Biz B events from viewerA and blocks explicit business_id=bizB
	eventsRec := doJSONRequest(t, h, http.MethodGet, "/api/v1/events?limit=50", viewerATok, nil)
	require.Equal(t, http.StatusOK, eventsRec.Code, eventsRec.Body.String())
	require.Contains(t, eventsRec.Body.String(), "drift.detected")
	require.Contains(t, eventsRec.Body.String(), "order-api")
	require.NotContains(t, eventsRec.Body.String(), "secret-api")

	require.Equal(t, http.StatusForbidden, doJSONRequest(t, h, http.MethodGet, fmt.Sprintf("/api/v1/events?business_id=%d", bizB), viewerATok, nil).Code)
	require.Equal(t, http.StatusForbidden, doJSONRequest(t, h, http.MethodGet, fmt.Sprintf("/api/v1/drift?business_id=%d", bizB), viewerATok, nil).Code)
}
