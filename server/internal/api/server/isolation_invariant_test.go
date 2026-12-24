package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	authn "github.com/openwende/cmdb/server/internal/auth"
	"github.com/openwende/cmdb/server/internal/core/mainline"
	"github.com/openwende/cmdb/server/internal/storage"
	"github.com/openwende/cmdb/server/internal/types"
)

func setupIsolationSQLiteServer(t *testing.T, opts Options) (*Server, *gorm.DB) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)

	coreDDL := []string{
		`CREATE TABLE businesses (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			created_at DATETIME,
			updated_at DATETIME,
			deleted_at DATETIME,
			created_by TEXT,
			updated_by TEXT,
			tenant_id TEXT NOT NULL,
			name TEXT NOT NULL,
			identifier TEXT NOT NULL,
			description TEXT,
			lifecycle TEXT NOT NULL DEFAULT 'online',
			timezone TEXT NOT NULL DEFAULT 'UTC',
			language TEXT NOT NULL DEFAULT 'en',
			maintainers TEXT,
			is_built_in BOOLEAN NOT NULL DEFAULT FALSE
		)`,
		`CREATE TABLE business_personnel (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			business_id BIGINT NOT NULL,
			role TEXT NOT NULL,
			identity TEXT NOT NULL,
			created_at DATETIME,
			updated_at DATETIME
		)`,
		`CREATE TABLE sets (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			business_id BIGINT NOT NULL,
			name TEXT NOT NULL,
			description TEXT,
			env_type TEXT,
			sort_order INTEGER NOT NULL DEFAULT 0,
			is_default BOOLEAN NOT NULL DEFAULT FALSE,
			created_at DATETIME,
			updated_at DATETIME,
			deleted_at DATETIME
		)`,
		`CREATE TABLE modules (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			set_id INTEGER NOT NULL,
			business_id BIGINT NOT NULL,
			service_template_id BIGINT,
			service_category_id BIGINT,
			name TEXT NOT NULL,
			description TEXT,
			service_type TEXT,
			sort_order INTEGER NOT NULL DEFAULT 0,
			is_default BOOLEAN NOT NULL DEFAULT FALSE,
			created_at DATETIME,
			updated_at DATETIME,
			deleted_at DATETIME
		)`,
		`CREATE TABLE hosts (
			id TEXT PRIMARY KEY,
			display_id INTEGER,
			created_at DATETIME,
			updated_at DATETIME,
			deleted_at DATETIME,
			tenant_id TEXT,
			created_by TEXT,
			updated_by TEXT,
			cloud_area_id TEXT,
			host_name TEXT NOT NULL,
			primary_ip TEXT,
			ip_addresses TEXT,
			cloud_vendor TEXT,
			cloud_instance_id TEXT,
			cloud_region TEXT,
			vpc_id TEXT,
			subnet_id TEXT,
			cpu INTEGER,
			memory INTEGER,
			disk_size INTEGER,
			os_type TEXT,
			os_version TEXT,
			status TEXT,
			is_destroyed BOOLEAN NOT NULL DEFAULT FALSE,
			cloud_metadata TEXT,
			custom_fields TEXT
		)`,
		`CREATE TABLE cloud_areas (
			id TEXT PRIMARY KEY,
			created_at DATETIME,
			updated_at DATETIME,
			deleted_at DATETIME,
			tenant_id TEXT,
			name TEXT NOT NULL,
			identifier TEXT NOT NULL,
			type TEXT NOT NULL,
			description TEXT,
			cloud_vendor TEXT,
			vpc_id TEXT,
			cidr_block TEXT,
			region TEXT,
			custom_fields TEXT
		)`,
		`CREATE TABLE host_node_memberships (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			host_id TEXT NOT NULL,
			node_kind TEXT NOT NULL,
			node_id BIGINT NOT NULL,
			business_id BIGINT,
			assigned_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			assigned_by TEXT,
			remark TEXT
		)`,
		`CREATE TABLE mainline_instances (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			model_name TEXT NOT NULL,
			business_id BIGINT NOT NULL,
			parent_id BIGINT,
			ref_id TEXT NOT NULL,
			name TEXT NOT NULL,
			path TEXT NOT NULL,
			level INTEGER NOT NULL,
			sort_order INTEGER NOT NULL DEFAULT 0,
			is_default BOOLEAN NOT NULL DEFAULT FALSE,
			extra TEXT DEFAULT '{}',
			created_at DATETIME,
			updated_at DATETIME,
			deleted_at DATETIME
		)`,
		`CREATE UNIQUE INDEX idx_mainline_instances_model_ref ON mainline_instances (model_name, ref_id)`,
		`CREATE TABLE model_unique_rules (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			model_uid TEXT NOT NULL,
			name TEXT NOT NULL,
			is_default BOOLEAN NOT NULL DEFAULT FALSE,
			is_auxiliary BOOLEAN NOT NULL DEFAULT FALSE,
			enabled BOOLEAN NOT NULL DEFAULT TRUE,
			ignore_if_all_empty BOOLEAN NOT NULL DEFAULT TRUE,
			description TEXT,
			created_by TEXT,
			updated_by TEXT,
			created_at DATETIME,
			updated_at DATETIME,
			deleted_at DATETIME
		)`,
		`CREATE TABLE model_unique_rule_fields (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			rule_id INTEGER NOT NULL,
			field_uid TEXT NOT NULL,
			sort_order INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME
		)`,
		`CREATE TABLE platform_settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL,
			description TEXT,
			updated_by TEXT,
			created_at DATETIME,
			updated_at DATETIME
		)`,
	}
	for _, stmt := range coreDDL {
		require.NoError(t, db.Exec(stmt).Error, stmt)
	}

	require.NoError(t, storage.MigrateRuntimeAuthSupportTables(db))
	require.NoError(t, storage.MigrateRuntimeSupportTables(db))
	require.NoError(t, storage.MigrateRuntimeResourceSupportTables(db))
	require.NoError(t, storage.MigrateRuntimeServiceCategorySupportTables(db))
	require.NoError(t, storage.MigrateRuntimeProcessSupportTables(db))

	require.NoError(t, storage.SeedAuthUsers(db))
	require.NoError(t, storage.SeedBuiltins(db))

	mainlineSvc := mainline.NewService(db)
	ctx := context.Background()
	require.NoError(t, mainlineSvc.EnsureBuiltinModels(ctx))
	require.NoError(t, mainlineSvc.EnsureTopologySettings(ctx))

	opts.MainlineService = mainlineSvc
	srv := New(newTestConfig(t), storage.NewDatabaseFromGORM(db), opts)
	return srv, db
}

func doMCPCall(t *testing.T, h http.Handler, token, tool string, args map[string]any) (int, map[string]any, bool) {
	t.Helper()
	if args == nil {
		args = map[string]any{}
	}
	raw, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      tool,
			"arguments": args,
		},
	})
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		return rec.Code, nil, true
	}
	var env struct {
		Result struct {
			IsError           bool           `json:"isError"`
			StructuredContent map[string]any `json:"structuredContent"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env), rec.Body.String())
	return rec.Code, env.Result.StructuredContent, env.Result.IsError
}

func TestBusinessScopeIsolationInvariantsRESTAndMCP(t *testing.T) {
	srv, db := setupIsolationSQLiteServer(t, Options{})
	h := srv.Handler()

	// Login default admin
	login := func(username, password string) types.AuthLoginResponse {
		rec := doJSONRequest(t, h, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
			"username": username,
			"password": password,
		})
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var resp types.AuthLoginResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		return resp
	}
	adminTok := login("admin", "admin123456").AccessToken

	// Seed two businesses with sets & modules via real REST endpoints
	createBiz := func(name, identifier string) uint64 {
		rec := doJSONRequest(t, h, http.MethodPost, "/api/v1/businesses", adminTok, map[string]any{
			"name":       name,
			"identifier": identifier,
		})
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		var env struct {
			Data struct {
				ID uint64 `json:"id"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
		require.NotZero(t, env.Data.ID)
		return env.Data.ID
	}
	createSet := func(bizID uint64, name string) uint64 {
		rec := doJSONRequest(t, h, http.MethodPost, "/api/v1/topology/sets", adminTok, map[string]any{
			"business_id": bizID,
			"name":        name,
			"env_type":    "prod",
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
	createMod := func(setID uint64, name string) uint64 {
		rec := doJSONRequest(t, h, http.MethodPost, "/api/v1/topology/modules", adminTok, map[string]any{
			"set_id":       setID,
			"name":         name,
			"service_type": "api",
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

	bizA := createBiz("支付业务A", "biz-alpha")
	bizB := createBiz("风控业务B", "biz-beta")
	setA := createSet(bizA, "prod-a")
	setB := createSet(bizB, "prod-b")
	modA := createMod(setA, "gateway-a")
	modB := createMod(setB, "engine-b")

	// Seed 3 hosts: hostA in modA, hostB in modB, hostPool in default resource pool directory
	seedHost := func(displayID int64, name, ip string) uuid.UUID {
		id := uuid.New()
		require.NoError(t, db.Exec(
			`INSERT INTO hosts (id, display_id, tenant_id, host_name, primary_ip, ip_addresses, os_type, status, is_destroyed, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, '{}', 'linux', 'running', FALSE, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
			id.String(), displayID, types.SystemTenantID, name, ip,
		).Error)
		return id
	}
	hostA := seedHost(101, "host-a-01", "10.10.1.11")
	hostB := seedHost(102, "host-b-01", "10.20.1.11")
	hostPool := seedHost(103, "host-pool-01", "10.90.1.11")

	var defaultDir types.ResourceDirectory
	require.NoError(t, db.Where("is_default = ?", true).First(&defaultDir).Error)

	// Place hostPool in default pool directory, hostA in modA, hostB in modB
	require.NoError(t, db.Exec(
		`INSERT INTO host_node_memberships (host_id, node_kind, node_id, business_id) VALUES (?, 'pool_directory', ?, NULL)`,
		hostPool.String(), defaultDir.ID,
	).Error)
	require.NoError(t, db.Exec(
		`INSERT INTO host_node_memberships (host_id, node_kind, node_id, business_id) VALUES (?, 'biz_module', ?, ?)`,
		hostA.String(), modA, bizA,
	).Error)
	require.NoError(t, db.Exec(
		`INSERT INTO host_node_memberships (host_id, node_kind, node_id, business_id) VALUES (?, 'biz_module', ?, ?)`,
		hostB.String(), modB, bizB,
	).Error)

	// Seed audit history records for Biz A and Biz B
	require.NoError(t, db.Exec(fmt.Sprintf(
		`INSERT INTO resource_histories (id, resource_id, model_uid, change_type, before_data, after_data, changed_by, changed_at, resource_name, biz_name)
		 VALUES
			(501, 101, 'host', 'update', '{"memory":8192,"business_id":"%d"}', '{"memory":16384,"business_id":"%d"}', 'admin', CURRENT_TIMESTAMP, 'host-a-01', '支付业务A'),
			(502, 102, 'host', 'update', '{"memory":8192,"business_id":"%d"}', '{"memory":32768,"business_id":"%d"}', 'admin', CURRENT_TIMESTAMP, 'host-b-01', '风控业务B')`,
		bizA, bizA, bizB, bizB,
	)).Error)

	// Seed process template in Biz B
	ptBRec := doJSONRequest(t, h, http.MethodPost, "/api/v1/process-templates", adminTok, map[string]any{
		"name":        "engine-proc",
		"business_id": bizB,
	})
	require.Equal(t, http.StatusCreated, ptBRec.Code, ptBRec.Body.String())

	// Create 3 scoped users via real admin API and obtain real Bearer JWTs
	createUserAndToken := func(username, password, role string, bizIDs []uint64) string {
		rec := doJSONRequest(t, h, http.MethodPost, "/api/v1/auth/users", adminTok, map[string]any{
			"username":     username,
			"display_name": username,
			"password":     password,
			"role":         role,
			"business_ids": bizIDs,
		})
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		var created types.AuthManagedUser
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))
		tok, err := srv.deps.jwtManager.IssueToken(created.ID, created.Username, []string{created.Role})
		require.NoError(t, err)
		return tok
	}

	editorATok := createUserAndToken("editor_a", "editorA123456", types.AuthRoleEditor, []uint64{bizA})
	viewerATok := createUserAndToken("viewer_a", "viewerA123456", types.AuthRoleViewer, []uint64{bizA})
	viewerNoneTok := createUserAndToken("viewer_none", "viewer0123456", types.AuthRoleViewer, []uint64{})

	// -------------------------------------------------------------------------
	// Invariant 1 & 4 & 5: REST <-> MCP exact visibility parity for ALL 4 users
	// -------------------------------------------------------------------------
	identities := []struct {
		name             string
		token            string
		expectedBizIDs   []uint64
		expectedHostIPs  []string
		expectPoolAccess bool
	}{
		{"admin", adminTok, []uint64{bizA, bizB}, []string{"10.10.1.11", "10.20.1.11", "10.90.1.11"}, true},
		{"editorA", editorATok, []uint64{bizA}, []string{"10.10.1.11", "10.90.1.11"}, true},
		{"viewerA", viewerATok, []uint64{bizA}, []string{"10.10.1.11"}, false},
		{"viewerNone", viewerNoneTok, []uint64{}, []string{}, false},
	}

	for _, id := range identities {
		t.Run("REST_MCP_parity_"+id.name, func(t *testing.T) {
			// REST businesses
			restBizRec := doJSONRequest(t, h, http.MethodGet, "/api/v1/businesses?limit=50&offset=0", id.token, nil)
			require.Equal(t, http.StatusOK, restBizRec.Code, restBizRec.Body.String())
			var restBizBody struct {
				Data struct {
					Items []struct {
						ID uint64 `json:"id"`
					} `json:"items"`
				} `json:"data"`
			}
			require.NoError(t, json.Unmarshal(restBizRec.Body.Bytes(), &restBizBody))
			restBizIDs := make([]uint64, 0, len(restBizBody.Data.Items))
			for _, b := range restBizBody.Data.Items {
				restBizIDs = append(restBizIDs, b.ID)
			}
			sort.Slice(restBizIDs, func(i, j int) bool { return restBizIDs[i] < restBizIDs[j] })
			require.Equal(t, id.expectedBizIDs, restBizIDs, "REST business list mismatch for %s", id.name)

			// MCP search_businesses
			mcpCode, mcpBizData, mcpErr := doMCPCall(t, h, id.token, "search_businesses", nil)
			require.Equal(t, http.StatusOK, mcpCode)
			require.False(t, mcpErr)
			mcpBizIDs := make([]uint64, 0)
			if rawList, ok := mcpBizData["businesses"].([]any); ok {
				for _, item := range rawList {
					mcpBizIDs = append(mcpBizIDs, uint64(item.(map[string]any)["business_id"].(float64)))
				}
			}
			sort.Slice(mcpBizIDs, func(i, j int) bool { return mcpBizIDs[i] < mcpBizIDs[j] })
			require.Equal(t, restBizIDs, mcpBizIDs, "REST vs MCP visible businesses diverged for %s", id.name)

			// REST hosts
			restHostRec := doJSONRequest(t, h, http.MethodGet, "/api/v1/hosts?page=1&page_size=50", id.token, nil)
			require.Equal(t, http.StatusOK, restHostRec.Code, restHostRec.Body.String())
			var restHostBody struct {
				Data struct {
					Items []struct {
						PrimaryIP string `json:"primary_ip"`
					} `json:"items"`
				} `json:"data"`
			}
			require.NoError(t, json.Unmarshal(restHostRec.Body.Bytes(), &restHostBody))
			restIPs := make([]string, 0, len(restHostBody.Data.Items))
			for _, host := range restHostBody.Data.Items {
				restIPs = append(restIPs, host.PrimaryIP)
			}
			sort.Strings(restIPs)
			require.Equal(t, id.expectedHostIPs, restIPs, "REST host list mismatch for %s", id.name)

			// MCP search_hosts
			mcpCode, mcpHostData, mcpErr := doMCPCall(t, h, id.token, "search_hosts", nil)
			require.Equal(t, http.StatusOK, mcpCode)
			require.False(t, mcpErr)
			mcpIPs := make([]string, 0)
			if rawList, ok := mcpHostData["hosts"].([]any); ok {
				for _, item := range rawList {
					mcpIPs = append(mcpIPs, item.(map[string]any)["ip"].(string))
				}
			}
			sort.Strings(mcpIPs)
			require.Equal(t, restIPs, mcpIPs, "REST vs MCP visible hosts diverged for %s", id.name)

			// Pool directory visibility parity (REST & MCP)
			restPoolRec := doJSONRequest(t, h, http.MethodGet, "/api/v1/resource-pool/directories", id.token, nil)
			require.Equal(t, http.StatusOK, restPoolRec.Code)
			var restPoolBody struct {
				Data []any `json:"data"`
			}
			require.NoError(t, json.Unmarshal(restPoolRec.Body.Bytes(), &restPoolBody))
			_, mcpPoolData, _ := doMCPCall(t, h, id.token, "list_pool_directories", nil)
			mcpDirs, _ := mcpPoolData["directories"].([]any)
			if id.expectPoolAccess {
				require.NotEmpty(t, restPoolBody.Data)
				require.NotEmpty(t, mcpDirs)
			} else {
				require.Empty(t, restPoolBody.Data)
				require.Empty(t, mcpDirs)
			}
		})
	}

	// -------------------------------------------------------------------------
	// Invariant 1 & 2: Cross-business read/write & resource pool enforcement
	// -------------------------------------------------------------------------
	t.Run("cross-business direct reads and writes are forbidden", func(t *testing.T) {
		// viewerA & editorA cannot read Biz B business, topology, hostB, hostB display detail, audit 502, process templates
		for _, tok := range []string{viewerATok, editorATok} {
			require.Equal(t, http.StatusForbidden, doJSONRequest(t, h, http.MethodGet, fmt.Sprintf("/api/v1/businesses/%d", bizB), tok, nil).Code)
			require.Equal(t, http.StatusForbidden, doJSONRequest(t, h, http.MethodGet, fmt.Sprintf("/api/v1/topology/tree?business_id=%d", bizB), tok, nil).Code)
			require.Equal(t, http.StatusForbidden, doJSONRequest(t, h, http.MethodGet, fmt.Sprintf("/api/v1/hosts/%s", hostB), tok, nil).Code)
			require.Equal(t, http.StatusForbidden, doJSONRequest(t, h, http.MethodGet, "/api/v1/hosts/display/102", tok, nil).Code)
			require.Equal(t, http.StatusForbidden, doJSONRequest(t, h, http.MethodGet, "/api/v1/audit/502", tok, nil).Code)
			auditListRec := doJSONRequest(t, h, http.MethodGet, "/api/v1/audit?page=1&page_size=50", tok, nil)
			require.Equal(t, http.StatusOK, auditListRec.Code)
			require.Contains(t, auditListRec.Body.String(), "host-a-01")
			require.NotContains(t, auditListRec.Body.String(), "host-b-01")
			require.Equal(t, http.StatusForbidden, doJSONRequest(t, h, http.MethodGet, fmt.Sprintf("/api/v1/process-templates?business_id=%d", bizB), tok, nil).Code)
			require.Equal(t, http.StatusForbidden, doJSONRequest(t, h, http.MethodGet, fmt.Sprintf("/api/v1/modules/%d/process-summary", modB), tok, nil).Code)
		}

		// viewerA cannot inspect pool host directly
		require.Equal(t, http.StatusForbidden, doJSONRequest(t, h, http.MethodGet, fmt.Sprintf("/api/v1/hosts/%s", hostPool), viewerATok, nil).Code)
		require.Equal(t, http.StatusForbidden, doJSONRequest(t, h, http.MethodGet, "/api/v1/hosts/display/103", viewerATok, nil).Code)

		// editorA cannot mutate Biz B, Host B, or allocate pool host into Mod B
		require.Equal(t, http.StatusForbidden, doJSONRequest(t, h, http.MethodPut, fmt.Sprintf("/api/v1/businesses/%d", bizB), editorATok, map[string]any{"name": "hijacked"}).Code)
		require.Equal(t, http.StatusForbidden, doJSONRequest(t, h, http.MethodPut, fmt.Sprintf("/api/v1/hosts/%s", hostB), editorATok, map[string]any{"host_name": "hijacked"}).Code)
		require.Equal(t, http.StatusForbidden, doJSONRequest(t, h, http.MethodDelete, fmt.Sprintf("/api/v1/hosts/%s", hostB), editorATok, nil).Code)
		require.Equal(t, http.StatusForbidden, doJSONRequest(t, h, http.MethodPost, "/api/v1/resource-pool/hosts/allocate", editorATok, map[string]any{
			"host_ids":         []string{hostPool.String()},
			"target_module_id": modB,
		}).Code)
		require.Equal(t, http.StatusForbidden, doJSONRequest(t, h, http.MethodPost, "/api/v1/resource-pool/hosts/reclaim", editorATok, map[string]any{
			"host_ids":     []string{hostB.String()},
			"directory_id": defaultDir.ID,
		}).Code)

		// editorA CAN allocate pool host to authorized Mod A and reclaim it back to pool
		allocRec := doJSONRequest(t, h, http.MethodPost, "/api/v1/resource-pool/hosts/allocate", editorATok, map[string]any{
			"host_ids":         []string{hostPool.String()},
			"target_module_id": modA,
		})
		require.Equal(t, http.StatusOK, allocRec.Code, allocRec.Body.String())

		reclaimRec := doJSONRequest(t, h, http.MethodPost, "/api/v1/resource-pool/hosts/reclaim", editorATok, map[string]any{
			"host_ids":     []string{hostPool.String()},
			"directory_id": defaultDir.ID,
		})
		require.Equal(t, http.StatusOK, reclaimRec.Code, reclaimRec.Body.String())
	})

	// -------------------------------------------------------------------------
	// Invariant 3: Dynamic model definitions stay open to editor; instances isolated
	// -------------------------------------------------------------------------
	t.Run("dynamic models open to editor while business-scoped instances are isolated", func(t *testing.T) {
		// editorA CAN define a new dynamic model & attribute
		createModelRec := doJSONRequest(t, h, http.MethodPost, "/api/v1/dynamic-models", editorATok, map[string]any{
			"uid":            "kv_cluster",
			"name":           "KV Cluster",
			"classification": "resource",
		})
		require.Equal(t, http.StatusCreated, createModelRec.Code, createModelRec.Body.String())

		createAttrRec := doJSONRequest(t, h, http.MethodPost, "/api/v1/dynamic-models/kv_cluster/attributes", editorATok, map[string]any{
			"field_uid":  "endpoint",
			"field_name": "Endpoint",
			"field_type": "string",
			"category":   "config",
		})
		require.Equal(t, http.StatusCreated, createAttrRec.Code, createAttrRec.Body.String())

		// editorA CAN create instance in Biz A
		instARec := doJSONRequest(t, h, http.MethodPost, "/api/v1/dynamic-models/kv_cluster/instances", editorATok, map[string]any{
			"business_id": bizA,
			"data":        map[string]any{"name": "kv-a", "endpoint": "10.10.1.99:6379"},
		})
		require.Equal(t, http.StatusCreated, instARec.Code, instARec.Body.String())

		// editorA CANNOT create instance in Biz B
		instBForbidden := doJSONRequest(t, h, http.MethodPost, "/api/v1/dynamic-models/kv_cluster/instances", editorATok, map[string]any{
			"business_id": bizB,
			"data":        map[string]any{"name": "kv-b-evil", "endpoint": "10.20.1.99:6379"},
		})
		require.Equal(t, http.StatusForbidden, instBForbidden.Code)

		// Admin creates instance in Biz B and one global (unscoped) instance
		instBRec := doJSONRequest(t, h, http.MethodPost, "/api/v1/dynamic-models/kv_cluster/instances", adminTok, map[string]any{
			"business_id": bizB,
			"data":        map[string]any{"name": "kv-b", "endpoint": "10.20.1.99:6379"},
		})
		require.Equal(t, http.StatusCreated, instBRec.Code, instBRec.Body.String())
		var instBEnv struct {
			Data struct {
				ResourceID uint64 `json:"resource_id"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(instBRec.Body.Bytes(), &instBEnv))
		instBID := instBEnv.Data.ResourceID

		// editorA & viewerA CANNOT get, update, or delete Biz B's instance
		require.Equal(t, http.StatusForbidden, doJSONRequest(t, h, http.MethodGet, fmt.Sprintf("/api/v1/dynamic-models/kv_cluster/instances/%d", instBID), viewerATok, nil).Code)
		require.Equal(t, http.StatusForbidden, doJSONRequest(t, h, http.MethodDelete, fmt.Sprintf("/api/v1/dynamic-models/kv_cluster/instances/%d", instBID), editorATok, nil).Code)
		require.Equal(t, http.StatusForbidden, doJSONRequest(t, h, http.MethodPost, "/api/v1/dynamic-models/kv_cluster/instances", editorATok, map[string]any{
			"resource_id": instBID,
			"data":        map[string]any{"name": "kv-b-overwritten", "endpoint": "10.20.1.99:6379"},
		}).Code)

		// ListInstances for viewerA returns kv-a and NEVER kv-b
		listRec := doJSONRequest(t, h, http.MethodGet, "/api/v1/dynamic-models/kv_cluster/instances", viewerATok, nil)
		require.Equal(t, http.StatusOK, listRec.Code, listRec.Body.String())
		require.Contains(t, listRec.Body.String(), "kv-a")
		require.NotContains(t, listRec.Body.String(), "kv-b")
	})

	// -------------------------------------------------------------------------
	// Invariant 6: Pluggable ScopeResolver cleanly overrides local DB table
	// -------------------------------------------------------------------------
	t.Run("pluggable external ScopeResolver controls both REST and MCP without local table bindings", func(t *testing.T) {
		externalUserID := uuid.New()
		customSrv, customDB := setupIsolationSQLiteServer(t, Options{
			ScopeResolver: authn.NewLookupScopeResolver(func(_ context.Context, uid uuid.UUID) ([]uint64, error) {
				if uid == externalUserID {
					return []uint64{42}, nil
				}
				return nil, nil
			}),
		})
		require.NoError(t, customDB.Exec(
			`INSERT INTO businesses (id, tenant_id, name, identifier, lifecycle) VALUES
				(42, ?, 'External Allowed Biz', 'ext-42', 'online'),
				(43, ?, 'External Hidden Biz', 'ext-43', 'online')`,
			types.SystemTenantID, types.SystemTenantID,
		).Error)

		extTok, err := customSrv.deps.jwtManager.IssueToken(externalUserID, "ext-viewer", []string{types.AuthRoleViewer})
		require.NoError(t, err)

		restRec := doJSONRequest(t, customSrv.Handler(), http.MethodGet, "/api/v1/businesses", extTok, nil)
		require.Equal(t, http.StatusOK, restRec.Code)
		require.Contains(t, restRec.Body.String(), "External Allowed Biz")
		require.NotContains(t, restRec.Body.String(), "External Hidden Biz")

		mcpCode, mcpData, mcpErr := doMCPCall(t, customSrv.Handler(), extTok, "search_businesses", nil)
		require.Equal(t, http.StatusOK, mcpCode)
		require.False(t, mcpErr)
		list := mcpData["businesses"].([]any)
		require.Len(t, list, 1)
		require.EqualValues(t, 42, list[0].(map[string]any)["business_id"])
	})
}
