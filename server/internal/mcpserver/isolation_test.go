package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	authn "github.com/openwende/cmdb/server/internal/auth"
	"github.com/openwende/cmdb/server/internal/types"
	"github.com/openwende/cmdb/server/pkg/config"
)

var hostBiz2 = uuid.MustParse("00000000-0000-0000-0000-000000000004")

func setupMultiBusinessQueryDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := setupQueryDB(t)
	exec := func(sql string, args ...any) { require.NoError(t, db.Exec(sql, args...).Error, sql) }

	// Seed second isolated business (1002) with its own set, module, host (display_id=4), and change history.
	exec(`INSERT INTO businesses VALUES (1002, '风控核心', 'demo-risk-core', 'online', NULL)`)
	exec(`INSERT INTO sets VALUES (20, 1002, '核心集群', 'prod', 0, 1, NULL)`)
	exec(`INSERT INTO modules VALUES (201, 20, 1002, '决策引擎', 'api', 1, NULL)`)
	now := time.Date(2026, 9, 20, 2, 0, 0, 0, time.UTC)
	exec(`INSERT INTO hosts VALUES (?, 4, 'risk-eng-01', '10.30.1.11', 8, 32768, 200, 'linux', 'v', 'running', 'tencent_cloud', 'ap-guangzhou', NULL, '{}', ?, ?, NULL)`,
		hostBiz2, now, now)
	exec(`INSERT INTO host_node_memberships VALUES (?, 'biz_module', 201, 1002)`, hostBiz2)
	exec(`INSERT INTO resource_histories VALUES (10, 4, 'host', 'update', ?, ?, 'ops-b', ?, '')`,
		`{"memory":16384,"business_id":"1002"}`,
		`{"memory":32768,"business_id":"1002"}`,
		time.Date(2026, 9, 17, 2, 0, 0, 0, time.UTC),
	)
	return db
}

type mcpCallResponse struct {
	Result struct {
		IsError           bool           `json:"isError"`
		StructuredContent map[string]any `json:"structuredContent"`
	} `json:"result"`
}

func callMCPToolHTTP(t *testing.T, handler http.Handler, token, tool string, args map[string]any) (int, mcpCallResponse) {
	t.Helper()
	if args == nil {
		args = map[string]any{}
	}
	payload, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      tool,
			"arguments": args,
		},
	})
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	var out mcpCallResponse
	if rec.Code == http.StatusOK {
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out), rec.Body.String())
	}
	return rec.Code, out
}

func TestMCPBusinessScopeIsolation(t *testing.T) {
	db := setupMultiBusinessQueryDB(t)
	jwt := authn.NewJWTManager(config.JWTConfig{
		Secret:            "test-secret-please-change-1234567890",
		Issuer:            "test",
		AccessTokenExpiry: time.Hour,
	})

	adminID := uuid.New()
	editorBiz1ID := uuid.New()
	viewerBiz1ID := uuid.New()
	viewerNoneID := uuid.New()

	scopes := map[uuid.UUID][]uint64{
		editorBiz1ID: {1001},
		viewerBiz1ID: {1001},
		viewerNoneID: {},
	}
	resolver := authn.NewLookupScopeResolver(func(_ context.Context, userID uuid.UUID) ([]uint64, error) {
		return scopes[userID], nil
	})
	handler := NewHandler(db, jwt, resolver)

	adminTok, err := jwt.IssueToken(adminID, "admin", []string{types.AuthRoleAdmin})
	require.NoError(t, err)
	editor1Tok, err := jwt.IssueToken(editorBiz1ID, "editor1", []string{types.AuthRoleEditor})
	require.NoError(t, err)
	viewer1Tok, err := jwt.IssueToken(viewerBiz1ID, "viewer1", []string{types.AuthRoleViewer})
	require.NoError(t, err)
	viewerNoneTok, err := jwt.IssueToken(viewerNoneID, "viewer0", []string{types.AuthRoleViewer})
	require.NoError(t, err)

	t.Run("search_businesses isolates unauthorized businesses", func(t *testing.T) {
		code, res := callMCPToolHTTP(t, handler, adminTok, "search_businesses", nil)
		require.Equal(t, http.StatusOK, code)
		require.False(t, res.Result.IsError)
		require.Len(t, res.Result.StructuredContent["businesses"], 2)

		for _, tok := range []string{editor1Tok, viewer1Tok} {
			code, res = callMCPToolHTTP(t, handler, tok, "search_businesses", nil)
			require.Equal(t, http.StatusOK, code)
			require.False(t, res.Result.IsError)
			list := res.Result.StructuredContent["businesses"].([]any)
			require.Len(t, list, 1)
			require.EqualValues(t, 1001, list[0].(map[string]any)["business_id"])
		}

		code, res = callMCPToolHTTP(t, handler, viewerNoneTok, "search_businesses", nil)
		require.Equal(t, http.StatusOK, code)
		require.False(t, res.Result.IsError)
		require.Empty(t, res.Result.StructuredContent["businesses"])
	})

	t.Run("get_business_topology blocks unauthorized business", func(t *testing.T) {
		code, res := callMCPToolHTTP(t, handler, viewer1Tok, "get_business_topology", map[string]any{"business_id": 1001})
		require.Equal(t, http.StatusOK, code)
		require.False(t, res.Result.IsError)

		code, res = callMCPToolHTTP(t, handler, viewer1Tok, "get_business_topology", map[string]any{"business_id": 1002})
		require.Equal(t, http.StatusOK, code)
		require.True(t, res.Result.IsError, "viewer1 must not read biz 1002 topology")
	})

	t.Run("search_hosts and get_host enforce business and pool visibility", func(t *testing.T) {
		// Admin sees all 4 hosts (1001 + 1002 + 2 pool)
		code, res := callMCPToolHTTP(t, handler, adminTok, "search_hosts", nil)
		require.Equal(t, http.StatusOK, code)
		require.EqualValues(t, 4, res.Result.StructuredContent["total"])

		// Editor1 sees biz 1001 host + 2 pool hosts = 3 (NEVER biz 1002 host)
		code, res = callMCPToolHTTP(t, handler, editor1Tok, "search_hosts", nil)
		require.Equal(t, http.StatusOK, code)
		require.EqualValues(t, 3, res.Result.StructuredContent["total"])

		// Viewer1 sees ONLY biz 1001 host = 1 (NEVER pool hosts, NEVER biz 1002)
		code, res = callMCPToolHTTP(t, handler, viewer1Tok, "search_hosts", nil)
		require.Equal(t, http.StatusOK, code)
		require.EqualValues(t, 1, res.Result.StructuredContent["total"])
		hosts := res.Result.StructuredContent["hosts"].([]any)
		require.Equal(t, "10.20.1.11", hosts[0].(map[string]any)["ip"])

		// Viewer1 searching pool returns 0 hosts
		code, res = callMCPToolHTTP(t, handler, viewer1Tok, "search_hosts", map[string]any{"location": "pool"})
		require.Equal(t, http.StatusOK, code)
		require.EqualValues(t, 0, res.Result.StructuredContent["total"])

		// ViewerNone sees 0 hosts
		code, res = callMCPToolHTTP(t, handler, viewerNoneTok, "search_hosts", nil)
		require.Equal(t, http.StatusOK, code)
		require.EqualValues(t, 0, res.Result.StructuredContent["total"])

		// get_host direct lookup by IP or host_id rejects unauthorized biz 1002 & pool (for viewer)
		_, res = callMCPToolHTTP(t, handler, viewer1Tok, "get_host", map[string]any{"ip": "10.30.1.11"})
		require.True(t, res.Result.IsError, "viewer1 must not get biz 1002 host")
		_, res = callMCPToolHTTP(t, handler, viewer1Tok, "get_host", map[string]any{"ip": "10.90.3.11"})
		require.True(t, res.Result.IsError, "viewer1 must not get pool host")
		_, res = callMCPToolHTTP(t, handler, editor1Tok, "get_host", map[string]any{"ip": "10.90.3.11"})
		require.False(t, res.Result.IsError, "editor1 with assigned business can inspect pool host")
		_, res = callMCPToolHTTP(t, handler, editor1Tok, "get_host", map[string]any{"ip": "10.30.1.11"})
		require.True(t, res.Result.IsError, "editor1 must not get biz 1002 host")
	})

	t.Run("query_host_changes never leaks unauthorized business history", func(t *testing.T) {
		// Direct lookup of biz 1002 host changes returns 0 records (by host_id) or error (by ip)
		code, res := callMCPToolHTTP(t, handler, viewer1Tok, "query_host_changes", map[string]any{"host_id": 4})
		require.Equal(t, http.StatusOK, code)
		require.EqualValues(t, 0, res.Result.StructuredContent["matched"])
		require.Empty(t, res.Result.StructuredContent["changes"])
		_, res = callMCPToolHTTP(t, handler, viewer1Tok, "query_host_changes", map[string]any{"ip": "10.30.1.11"})
		require.True(t, res.Result.IsError)

		// Unscoped query_host_changes for viewer1 never returns record 10 (biz 1002)
		code, res = callMCPToolHTTP(t, handler, viewer1Tok, "query_host_changes", map[string]any{"limit": 50})
		require.Equal(t, http.StatusOK, code)
		require.False(t, res.Result.IsError)
		for _, item := range res.Result.StructuredContent["changes"].([]any) {
			recID := item.(map[string]any)["record_id"]
			require.NotEqualValues(t, 10, recID, "biz 1002 audit record leaked into viewer1 MCP changes")
		}

		// ViewerNone sees 0 changes
		code, res = callMCPToolHTTP(t, handler, viewerNoneTok, "query_host_changes", map[string]any{"limit": 50})
		require.Equal(t, http.StatusOK, code)
		require.EqualValues(t, 0, res.Result.StructuredContent["matched"])
	})

	t.Run("list_pool_directories obeys resource pool policy", func(t *testing.T) {
		_, adminRes := callMCPToolHTTP(t, handler, adminTok, "list_pool_directories", nil)
		require.Len(t, adminRes.Result.StructuredContent["directories"], 2)

		_, editorRes := callMCPToolHTTP(t, handler, editor1Tok, "list_pool_directories", nil)
		require.Len(t, editorRes.Result.StructuredContent["directories"], 2)

		_, viewerRes := callMCPToolHTTP(t, handler, viewer1Tok, "list_pool_directories", nil)
		require.Empty(t, viewerRes.Result.StructuredContent["directories"])

		_, noneRes := callMCPToolHTTP(t, handler, viewerNoneTok, "list_pool_directories", nil)
		require.Empty(t, noneRes.Result.StructuredContent["directories"])
	})

	t.Run("MCP fails closed with HTTP 500 when ScopeResolver returns an error", func(t *testing.T) {
		failingHandler := NewHandler(db, jwt, authn.NewLookupScopeResolver(func(context.Context, uuid.UUID) ([]uint64, error) {
			return nil, errors.New("external iam timeout")
		}))
		code, _ := callMCPToolHTTP(t, failingHandler, viewer1Tok, "search_businesses", nil)
		require.Equal(t, http.StatusInternalServerError, code)
	})
}
