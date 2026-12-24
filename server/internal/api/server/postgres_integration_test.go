package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/openwende/cmdb/server/internal/core/mainline"
	"github.com/openwende/cmdb/server/internal/storage"
	"github.com/openwende/cmdb/server/internal/types"
)

func openIntegrationPostgres(t *testing.T) (*storage.Database, func()) {
	t.Helper()

	dsn := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping real PostgreSQL integration test")
	}

	rootDB, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	rootSQL, err := rootDB.DB()
	require.NoError(t, err)

	schema := "it_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	require.NoError(t, rootDB.Exec(fmt.Sprintf(`CREATE SCHEMA "%s"`, schema)).Error)

	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	scopedDSN := dsn + sep + "search_path=" + schema

	db, err := gorm.Open(postgres.Open(scopedDSN), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)

	// Apply every canonical SQL migration in lexical order against real PostgreSQL.
	migrationsDir := filepath.Join(serverRootDir(t), "migrations")
	entries, err := os.ReadDir(migrationsDir)
	require.NoError(t, err)

	var upFiles []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".up.sql") {
			upFiles = append(upFiles, entry.Name())
		}
	}
	sort.Strings(upFiles)
	require.NotEmpty(t, upFiles)

	for _, name := range upFiles {
		rawSQL, readErr := os.ReadFile(filepath.Join(migrationsDir, name))
		require.NoError(t, readErr)
		_, execErr := sqlDB.Exec(string(rawSQL))
		require.NoErrorf(t, execErr, "canonical migration %s failed on PostgreSQL", name)
	}

	cleanup := func() {
		_ = sqlDB.Close()
		_ = rootDB.Exec(fmt.Sprintf(`DROP SCHEMA IF EXISTS "%s" CASCADE`, schema)).Error
		_ = rootSQL.Close()
	}

	return storage.NewDatabaseFromGORM(db), cleanup
}

func doJSONRequest(
	t *testing.T,
	handler http.Handler,
	method string,
	path string,
	token string,
	payload any,
) *httptest.ResponseRecorder {
	t.Helper()

	var bodyReader *bytes.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		require.NoError(t, err)
		bodyReader = bytes.NewReader(raw)
	} else {
		bodyReader = bytes.NewReader(nil)
	}

	req := httptest.NewRequest(method, path, bodyReader)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestPostgresCanonicalEndToEndAndInvariants(t *testing.T) {
	gin.SetMode(gin.TestMode)

	db, cleanup := openIntegrationPostgres(t)
	defer cleanup()

	gormDB := db.DB()
	ctx := context.Background()

	// Seed builtins exactly like cmd/business-server does on a fresh PostgreSQL database.
	require.NoError(t, storage.SeedAuthUsers(gormDB))
	require.NoError(t, storage.SeedBuiltins(gormDB))
	mainlineSvc := mainline.NewService(gormDB)
	require.NoError(t, mainlineSvc.EnsureBuiltinModels(ctx))
	require.NoError(t, mainlineSvc.EnsureTopologySettings(ctx))

	srv := New(newTestConfig(t), db, Options{
		Version:         "pg-integration",
		MainlineService: mainlineSvc,
	})
	h := srv.Handler()

	// 1. Auth login + user-options directory (viewer can read active user options, cannot mutate)
	adminLoginRec := doJSONRequest(t, h, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"username": "admin",
		"password": "admin123456",
	})
	require.Equal(t, http.StatusOK, adminLoginRec.Code, adminLoginRec.Body.String())
	var adminLogin types.AuthLoginResponse
	require.NoError(t, json.Unmarshal(adminLoginRec.Body.Bytes(), &adminLogin))
	adminToken := adminLogin.AccessToken

	viewerLoginRec := doJSONRequest(t, h, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"username": "viewer",
		"password": "viewer123456",
	})
	require.Equal(t, http.StatusOK, viewerLoginRec.Code, viewerLoginRec.Body.String())
	var viewerLogin types.AuthLoginResponse
	require.NoError(t, json.Unmarshal(viewerLoginRec.Body.Bytes(), &viewerLogin))
	viewerToken := viewerLogin.AccessToken

	userOptsRec := doJSONRequest(t, h, http.MethodGet, "/api/v1/auth/user-options", viewerToken, nil)
	require.Equal(t, http.StatusOK, userOptsRec.Code, userOptsRec.Body.String())
	var userOpts types.AuthUserOptionsResponse
	require.NoError(t, json.Unmarshal(userOptsRec.Body.Bytes(), &userOpts))
	require.GreaterOrEqual(t, userOpts.Total, 3)

	viewerMutateRec := doJSONRequest(t, h, http.MethodPost, "/api/v1/businesses", viewerToken, map[string]any{
		"name": "forbidden-biz",
	})
	require.Equal(t, http.StatusForbidden, viewerMutateRec.Code)

	// 2. Business + canonical topology initialization + host lifecycle invariants
	bizRec := doJSONRequest(t, h, http.MethodPost, "/api/v1/businesses", adminToken, map[string]any{
		"name":       "pg-e2e-biz",
		"identifier": "pg-e2e-biz",
	})
	require.Equal(t, http.StatusCreated, bizRec.Code, bizRec.Body.String())

	var bizEnvelope struct {
		Data struct {
			ID uint64 `json:"id"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(bizRec.Body.Bytes(), &bizEnvelope))
	require.NotZero(t, bizEnvelope.Data.ID)
	bizID := bizEnvelope.Data.ID

	setRec := doJSONRequest(t, h, http.MethodPost, "/api/v1/topology/sets", adminToken, map[string]any{
		"business_id": bizID,
		"name":        "prod-set",
		"env_type":    "prod",
	})
	require.Equal(t, http.StatusCreated, setRec.Code, setRec.Body.String())
	var setEnvelope struct {
		Code int `json:"code"`
		Data struct {
			ID uint64 `json:"id"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(setRec.Body.Bytes(), &setEnvelope))
	require.Equal(t, 0, setEnvelope.Code)
	require.NotZero(t, setEnvelope.Data.ID)

	modARec := doJSONRequest(t, h, http.MethodPost, "/api/v1/topology/modules", adminToken, map[string]any{
		"business_id":  bizID,
		"set_id":       setEnvelope.Data.ID,
		"name":         "api-mod",
		"service_type": "api",
	})
	require.Equal(t, http.StatusCreated, modARec.Code, modARec.Body.String())
	var modAEnvelope struct {
		Code int `json:"code"`
		Data struct {
			ID uint64 `json:"id"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(modARec.Body.Bytes(), &modAEnvelope))
	require.NotZero(t, modAEnvelope.Data.ID)

	modBRec := doJSONRequest(t, h, http.MethodPost, "/api/v1/topology/modules", adminToken, map[string]any{
		"business_id":  bizID,
		"set_id":       setEnvelope.Data.ID,
		"name":         "worker-mod",
		"service_type": "other",
	})
	require.Equal(t, http.StatusCreated, modBRec.Code, modBRec.Body.String())
	var modBEnvelope struct {
		Code int `json:"code"`
		Data struct {
			ID uint64 `json:"id"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(modBRec.Body.Bytes(), &modBEnvelope))
	require.NotZero(t, modBEnvelope.Data.ID)

	// Create host in resource pool, allocate to modA, transfer to modB, assert membership invariant.
	hostRec := doJSONRequest(t, h, http.MethodPost, "/api/v1/hosts", adminToken, map[string]any{
		"host_name":  "pg-host-01",
		"primary_ip": "10.88.0.10",
		"os_type":    "linux",
	})
	require.Equal(t, http.StatusCreated, hostRec.Code, hostRec.Body.String())
	var createdHost struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(hostRec.Body.Bytes(), &createdHost))
	require.NotEmpty(t, createdHost.ID)

	allocRec := doJSONRequest(t, h, http.MethodPost, "/api/v1/resource-pool/hosts/allocate", adminToken, map[string]any{
		"target_module_id": modAEnvelope.Data.ID,
		"host_ids":         []string{createdHost.ID},
	})
	require.Equal(t, http.StatusOK, allocRec.Code, allocRec.Body.String())

	transferRec := doJSONRequest(t, h, http.MethodPost, "/api/v1/topology/hosts/transfer", adminToken, map[string]any{
		"host_ids":         []string{createdHost.ID},
		"source_module_id": modAEnvelope.Data.ID,
		"target_module_id": modBEnvelope.Data.ID,
	})
	require.Equal(t, http.StatusOK, transferRec.Code, transferRec.Body.String())

	// Invariant: host_node_memberships contains exactly one active canonical module membership (modB)
	// and zero stale pool/modA memberships.
	var memberships []types.HostNodeMembership
	require.NoError(t, gormDB.Where("host_id = ?", createdHost.ID).Find(&memberships).Error)
	require.Len(t, memberships, 1, "host must have exactly one membership after transfer from modA to modB")
	require.Equal(t, types.NodeKindBizModule, memberships[0].NodeKind)
	require.Equal(t, modBEnvelope.Data.ID, memberships[0].NodeID)

	// 3. Unified dynamic models (B-set) CRUD on real PostgreSQL JSONB
	modelRec := doJSONRequest(t, h, http.MethodPost, "/api/v1/dynamic-models", adminToken, map[string]any{
		"uid":            "pg_cache_node",
		"name":           "PG Cache Node",
		"classification": "resource",
	})
	require.Equal(t, http.StatusCreated, modelRec.Code, modelRec.Body.String())

	attrRec := doJSONRequest(t, h, http.MethodPost, "/api/v1/dynamic-models/pg_cache_node/attributes", adminToken, map[string]any{
		"field_uid":  "endpoint",
		"field_name": "Endpoint",
		"field_type": "string",
		"category":   "config",
	})
	require.Equal(t, http.StatusCreated, attrRec.Code, attrRec.Body.String())

	instRec := doJSONRequest(t, h, http.MethodPost, "/api/v1/dynamic-models/pg_cache_node/instances", adminToken, map[string]any{
		"data": map[string]any{
			"name":     "redis-01",
			"endpoint": "10.88.0.20:6379",
		},
	})
	require.Equal(t, http.StatusCreated, instRec.Code, instRec.Body.String())

	listInstRec := doJSONRequest(t, h, http.MethodGet, "/api/v1/dynamic-models/pg_cache_node/instances", viewerToken, nil)
	require.Equal(t, http.StatusOK, listInstRec.Code, listInstRec.Body.String())
	require.Contains(t, listInstRec.Body.String(), "10.88.0.20:6379")

	// 4. ADR-5 Business-level isolation parity on real PostgreSQL (REST + /mcp)
	bizBRec := doJSONRequest(t, h, http.MethodPost, "/api/v1/businesses", adminToken, map[string]any{
		"name":       "pg-isolated-biz-b",
		"identifier": "pg-isolated-biz-b",
	})
	require.Equal(t, http.StatusCreated, bizBRec.Code, bizBRec.Body.String())
	var bizBEnvelope struct {
		Data struct {
			ID uint64 `json:"id"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(bizBRec.Body.Bytes(), &bizBEnvelope))
	bizBID := bizBEnvelope.Data.ID

	// Assign seeded viewer to bizID only via real admin user update API
	assignRec := doJSONRequest(t, h, http.MethodPut, "/api/v1/auth/users/"+viewerLogin.User.ID.String(), adminToken, map[string]any{
		"display_name": viewerLogin.User.DisplayName,
		"status":       types.AuthUserStatusActive,
		"role":         types.AuthRoleViewer,
		"business_ids": []uint64{bizID},
	})
	require.Equal(t, http.StatusOK, assignRec.Code, assignRec.Body.String())

	// REST: viewer sees bizID, cannot read bizBID
	viewerBizList := doJSONRequest(t, h, http.MethodGet, "/api/v1/businesses?limit=50&offset=0", viewerToken, nil)
	require.Equal(t, http.StatusOK, viewerBizList.Code)
	require.Contains(t, viewerBizList.Body.String(), "pg-e2e-biz")
	require.NotContains(t, viewerBizList.Body.String(), "pg-isolated-biz-b")
	require.Equal(t, http.StatusForbidden, doJSONRequest(t, h, http.MethodGet, fmt.Sprintf("/api/v1/businesses/%d", bizBID), viewerToken, nil).Code)

	// MCP: viewer sees exact same business set via /mcp
	mcpCode, mcpBizData, mcpErr := doMCPCall(t, h, viewerToken, "search_businesses", nil)
	require.Equal(t, http.StatusOK, mcpCode)
	require.False(t, mcpErr)
	mcpBusinesses := mcpBizData["businesses"].([]any)
	require.Len(t, mcpBusinesses, 1)
	require.EqualValues(t, bizID, mcpBusinesses[0].(map[string]any)["business_id"])

	// 5. P3 Layer-1 idempotent discovery, drift reconciliation, impact analysis & event stream on PostgreSQL
	disc1 := doJSONRequest(t, h, http.MethodPost, "/api/v1/discovery/report", adminToken, map[string]any{
		"model_uid":        "pg_cache_node",
		"external_key":     "pg-redis-ext-01",
		"business_id":      bizID,
		"observed_configs": map[string]any{"name": "redis-ext-01", "endpoint": "10.88.0.21:6379"},
		"reported_by":      "pg-collector",
		"auto_create":      true,
	})
	require.Equal(t, http.StatusOK, disc1.Code, disc1.Body.String())
	var disc1Env struct {
		Data types.DiscoveryReportResult `json:"data"`
	}
	require.NoError(t, json.Unmarshal(disc1.Body.Bytes(), &disc1Env))
	require.True(t, disc1Env.Data.Created)
	require.Equal(t, types.DriftStatusInSync, disc1Env.Data.DriftStatus)

	// Re-reporting with mutated actual config detects drift on PostgreSQL JSONB
	disc2 := doJSONRequest(t, h, http.MethodPost, "/api/v1/discovery/report", adminToken, map[string]any{
		"model_uid":        "pg_cache_node",
		"external_key":     "pg-redis-ext-01",
		"business_id":      bizID,
		"observed_configs": map[string]any{"name": "redis-ext-01", "endpoint": "10.88.0.99:6379"},
		"reported_by":      "pg-collector",
		"auto_create":      true,
	})
	require.Equal(t, http.StatusOK, disc2.Code, disc2.Body.String())
	var disc2Env struct {
		Data types.DiscoveryReportResult `json:"data"`
	}
	require.NoError(t, json.Unmarshal(disc2.Body.Bytes(), &disc2Env))
	require.False(t, disc2Env.Data.Created)
	require.Equal(t, disc1Env.Data.ResourceID, disc2Env.Data.ResourceID)
	require.Equal(t, types.DriftStatusDrifted, disc2Env.Data.DriftStatus)
	require.Len(t, disc2Env.Data.DriftFields, 1)

	driftListRec := doJSONRequest(t, h, http.MethodGet, "/api/v1/drift?status=drifted", viewerToken, nil)
	require.Equal(t, http.StatusOK, driftListRec.Code, driftListRec.Body.String())
	require.Contains(t, driftListRec.Body.String(), "pg-redis-ext-01")

	eventsRec := doJSONRequest(t, h, http.MethodGet, "/api/v1/events?limit=20", viewerToken, nil)
	require.Equal(t, http.StatusOK, eventsRec.Code, eventsRec.Body.String())
	require.Contains(t, eventsRec.Body.String(), types.EventDriftDetected)

	// 6. Retired endpoints remain 404 on real server
	require.Equal(t, http.StatusNotFound, doJSONRequest(t, h, http.MethodGet, "/api/v2/types", viewerToken, nil).Code)
	require.Equal(t, http.StatusNotFound, doJSONRequest(t, h, http.MethodGet, "/api/v1/models", viewerToken, nil).Code)
}
