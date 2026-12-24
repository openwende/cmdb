package server

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/openwende/cmdb/server/internal/types"
)

func serverRootDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)
	// file is .../server/internal/api/server/architecture_test.go
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
}

func walkNonTestGoFiles(t *testing.T, root string, visit func(relPath string, fset *token.FileSet, file *ast.File, raw string)) {
	t.Helper()
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		parsed, err := parser.ParseFile(fset, path, content, 0)
		if err != nil {
			return err
		}
		visit(filepath.ToSlash(rel), fset, parsed, string(content))
		return nil
	})
	require.NoError(t, err)
}

func TestArchitectureLayerDependencies(t *testing.T) {
	root := serverRootDir(t)
	internalRoot := filepath.Join(root, "internal")

	walkNonTestGoFiles(t, internalRoot, func(relPath string, _ *token.FileSet, file *ast.File, _ string) {
		for _, imp := range file.Imports {
			importPath := strings.Trim(imp.Path.Value, `"`)

			require.NotEqual(t, "gorm.io/driver/sqlite", importPath,
				"%s imports sqlite in production code; PostgreSQL is the sole production database", relPath)
			require.NotContains(t, importPath, "/internal/core/resource_graph",
				"%s imports retired resource_graph package (ADR-2)", relPath)

			switch {
			case strings.HasPrefix(relPath, "types/"):
				require.NotContains(t, importPath, "/internal/storage", "%s: types must stay leaf (no storage import)", relPath)
				require.NotContains(t, importPath, "/internal/core", "%s: types must stay leaf (no core import)", relPath)
				require.NotContains(t, importPath, "/internal/api", "%s: types must stay leaf (no api import)", relPath)
				require.NotContains(t, importPath, "/internal/mcpserver", "%s: types must stay leaf (no mcpserver import)", relPath)
			case strings.HasPrefix(relPath, "storage/"):
				require.NotContains(t, importPath, "/internal/core", "%s: storage must not depend on core", relPath)
				require.NotContains(t, importPath, "/internal/api", "%s: storage must not depend on api", relPath)
				require.NotContains(t, importPath, "/internal/mcpserver", "%s: storage must not depend on mcpserver", relPath)
			case strings.HasPrefix(relPath, "core/"):
				require.NotContains(t, importPath, "/internal/api", "%s: core must not depend on HTTP api layer", relPath)
				require.NotContains(t, importPath, "/internal/mcpserver", "%s: core must not depend on mcpserver", relPath)
			}
		}
	})
}

func TestArchitectureNoRetiredRoutesOrUntrustedTenantHeader(t *testing.T) {
	root := serverRootDir(t)

	walkNonTestGoFiles(t, filepath.Join(root, "internal"), func(relPath string, _ *token.FileSet, file *ast.File, _ string) {
		ast.Inspect(file, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			val := strings.Trim(lit.Value, "`\"")

			if strings.HasPrefix(relPath, "api/") || strings.HasPrefix(relPath, "mcpserver/") {
				require.NotEqual(t, "X-Tenant-ID", val,
					"%s must not read untrusted client X-Tenant-ID header (ADR-5); use systemTenantUUID", relPath)
				require.False(t, strings.Contains(val, "/api/v2"),
					"%s references retired /api/v2 route (ADR-2)", relPath)
			}
			if strings.HasPrefix(relPath, "api/server/") {
				require.False(t, val == "/api/v1/models" || strings.HasPrefix(val, "/api/v1/models/"),
					"%s references retired A-set /api/v1/models route (ADR-4); use /dynamic-models and /model-groups", relPath)
			}
			return true
		})
	})
}

func TestArchitectureMCPAndRBACGuards(t *testing.T) {
	gin.SetMode(gin.TestMode)
	srv := New(newTestConfig(t), newTestDatabase(t), Options{})

	t.Run("MCP rejects unauthenticated requests", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		require.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("Viewer role cannot perform mutating API requests", func(t *testing.T) {
		viewerToken, err := srv.deps.jwtManager.IssueToken(
			uuid.New(),
			"viewer",
			[]string{types.AuthRoleViewer},
		)
		require.NoError(t, err)

		for _, tc := range []struct {
			method string
			path   string
		}{
			{http.MethodPost, "/api/v1/businesses"},
			{http.MethodPut, "/api/v1/businesses/1"},
			{http.MethodDelete, "/api/v1/businesses/1"},
			{http.MethodPost, "/api/v1/dynamic-models"},
		} {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{}`))
			req.Header.Set("Authorization", "Bearer "+viewerToken)
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			srv.Handler().ServeHTTP(rec, req)
			require.Equal(t, http.StatusForbidden, rec.Code, "viewer should be forbidden on %s %s", tc.method, tc.path)
		}
	})

	t.Run("REST middleware and MCP share the exact same ScopeResolver seam", func(t *testing.T) {
		require.NotNil(t, srv.deps.scopeResolver)
		require.Equal(t, srv.deps.scopeResolver, srv.deps.authMiddleware.ScopeResolver())
	})

	t.Run("Retired A-set /api/v1/models is never mounted", func(t *testing.T) {
		for _, route := range srv.router.Routes() {
			require.False(t, route.Path == "/api/v1/models" || strings.HasPrefix(route.Path, "/api/v1/models/"),
				"retired A-set route still mounted: %s %s", route.Method, route.Path)
		}
	})
}

func TestArchitectureMigrationsArePaired(t *testing.T) {
	migrationsDir := filepath.Join(serverRootDir(t), "migrations")
	entries, err := os.ReadDir(migrationsDir)
	require.NoError(t, err)

	ups := map[string]bool{}
	downs := map[string]bool{}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasSuffix(name, ".up.sql") {
			ups[strings.TrimSuffix(name, ".up.sql")] = true
		} else if strings.HasSuffix(name, ".down.sql") {
			downs[strings.TrimSuffix(name, ".down.sql")] = true
		}
	}
	require.NotEmpty(t, ups, "expected canonical SQL migrations in server/migrations")
	require.Equal(t, ups, downs, "every .up.sql migration must have a matching .down.sql pair")
}
