package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/openwende/cmdb/server/internal/api/contract"
	"github.com/openwende/cmdb/server/internal/api/server"
)

func main() {
	checkOnly := flag.Bool("check", false, "verify generated OpenAPI YAML and TypeScript contract are up to date")
	openapiOut := flag.String("openapi", "openapi/openapi.yaml", "path to OpenAPI 3.1 YAML output (relative to server/)")
	tsOut := flag.String("ts", "../web/src/api/generated/schema.ts", "path to generated TypeScript contract (relative to server/)")
	flag.Parse()

	ginRoutes, err := server.LiveRoutes()
	if err != nil {
		fatalf("inspect live routes: %v", err)
	}
	routes := make([]contract.RouteInfo, len(ginRoutes))
	for i, r := range ginRoutes {
		routes[i] = contract.RouteInfo{Method: r.Method, Path: r.Path}
	}

	spec, err := contract.BuildSpec(routes)
	if err != nil {
		fatalf("build OpenAPI spec: %v", err)
	}

	yamlBytes, err := contract.RenderOpenAPIYAML(spec)
	if err != nil {
		fatalf("render OpenAPI YAML: %v", err)
	}
	tsBytes, err := contract.RenderTypeScript(spec)
	if err != nil {
		fatalf("render TypeScript contract: %v", err)
	}

	targets := []struct {
		path    string
		content []byte
	}{
		{*openapiOut, yamlBytes},
		{*tsOut, tsBytes},
	}

	if *checkOnly {
		var drifted []string
		for _, target := range targets {
			existing, readErr := os.ReadFile(target.path)
			if readErr != nil || !bytes.Equal(existing, target.content) {
				drifted = append(drifted, target.path)
			}
		}
		if len(drifted) > 0 {
			fatalf("contract drift detected in %v; run 'make gen-contract'", drifted)
		}
		fmt.Println("OpenAPI and TypeScript contracts are up to date.")
		return
	}

	for _, target := range targets {
		if err := os.MkdirAll(filepath.Dir(target.path), 0o755); err != nil {
			fatalf("mkdir %s: %v", filepath.Dir(target.path), err)
		}
		if err := os.WriteFile(target.path, target.content, 0o644); err != nil {
			fatalf("write %s: %v", target.path, err)
		}
		fmt.Printf("generated %s (%d bytes)\n", target.path, len(target.content))
	}
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "gen-contract: "+format+"\n", args...)
	os.Exit(1)
}
