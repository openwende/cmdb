package server

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/openwende/cmdb/server/internal/api/contract"
)

func TestOpenAPIRouteCoverageAndZeroDrift(t *testing.T) {
	ginRoutes, err := LiveRoutes()
	require.NoError(t, err)

	routes := make([]contract.RouteInfo, len(ginRoutes))
	for i, r := range ginRoutes {
		routes[i] = contract.RouteInfo{Method: r.Method, Path: r.Path}
	}

	spec, err := contract.BuildSpec(routes)
	require.NoError(t, err, "every live /api/v1/* route must be registered in internal/api/contract/registry.go")
	require.NotEmpty(t, spec.Paths)
	require.NotEmpty(t, spec.Components.Schemas)

	expectedYAML, err := contract.RenderOpenAPIYAML(spec)
	require.NoError(t, err)
	expectedTS, err := contract.RenderTypeScript(spec)
	require.NoError(t, err)

	serverRoot := serverRootDir(t)
	repoRoot := filepath.Dir(serverRoot)

	openapiPath := filepath.Join(serverRoot, "openapi", "openapi.yaml")
	actualYAML, err := os.ReadFile(openapiPath)
	require.NoError(t, err, "missing %s; run 'make gen-contract'", openapiPath)
	require.Equal(t, string(expectedYAML), string(actualYAML), "OpenAPI contract drifted; run 'make gen-contract'")

	tsPath := filepath.Join(repoRoot, "web", "src", "api", "generated", "schema.ts")
	actualTS, err := os.ReadFile(tsPath)
	require.NoError(t, err, "missing %s; run 'make gen-contract'", tsPath)
	require.Equal(t, string(expectedTS), string(actualTS), "TypeScript contract drifted; run 'make gen-contract'")
}
