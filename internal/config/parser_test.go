package config_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"krakend-local-proxy/internal/config"
)

// writeFile is a helper to write a file inside a temp dir.
func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("writeFile: %v", err)
	}
	return path
}

// ---- Parser tests ----

func TestParseServiceFile_OpenAPI3(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "service.json", `{
		"openapi": "3.0.4",
		"info": {
			"title": "Billing API",
			"version": "v1.0",
			"host": "https://dev-billing-api.app.fintech.com"
		},
		"paths": {
			"/api/v1/billing/periods": {
				"post": {
					"summary": "FMS-billing-periods",
					"description": "/v1/billing/periods"
				}
			}
		}
	}`)

	svc, err := config.ParseServiceFile(filepath.Join(dir, "service.json"), "billing-apis", "v1", "fms")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if svc.Title != "Billing API" {
		t.Errorf("title = %q, want %q", svc.Title, "Billing API")
	}
	if svc.Host != "https://dev-billing-api.app.fintech.com" {
		t.Errorf("host = %q, want correct host", svc.Host)
	}
	if svc.Protocol != config.ProtocolHTTP {
		t.Errorf("protocol = %v, want HTTP", svc.Protocol)
	}
	if svc.Workspace != "fms" {
		t.Errorf("workspace = %q, want fms", svc.Workspace)
	}
	if len(svc.Routes) != 1 {
		t.Fatalf("routes count = %d, want 1", len(svc.Routes))
	}

	r := svc.Routes[0]
	if r.Name != "FMS-billing-periods" {
		t.Errorf("name = %q, want %q", r.Name, "FMS-billing-periods")
	}
	if r.GatewayPath != "/v1/billing/periods" {
		t.Errorf("gatewayPath = %q, want %q", r.GatewayPath, "/v1/billing/periods")
	}
	if r.DownstreamPath != "/api/v1/billing/periods" {
		t.Errorf("downstreamPath = %q", r.DownstreamPath)
	}
	if r.Method != "POST" {
		t.Errorf("method = %q, want POST", r.Method)
	}
	if r.Workspace != "fms" {
		t.Errorf("route workspace = %q, want fms", r.Workspace)
	}
}

func TestParseServiceFile_Swagger2(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "service.json", `{
		"swagger": "2.0",
		"info": {
			"title": "FMS.Auth.Api",
			"version": "v1",
			"host": "https://dev-auth-api.fintech.net/"
		},
		"paths": {
			"/api/v1/auth2/login": {
				"post": {
					"summary": "v1-auth2-login",
					"description": "/v1/auth2/login"
				}
			}
		}
	}`)

	svc, err := config.ParseServiceFile(filepath.Join(dir, "service.json"), "auth-apis", "v1", "fms")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Trailing slash should be stripped from host.
	if svc.Host != "https://dev-auth-api.fintech.net" {
		t.Errorf("host = %q, want trailing slash stripped", svc.Host)
	}
	if len(svc.Routes) != 1 {
		t.Fatalf("routes count = %d, want 1", len(svc.Routes))
	}
}

func TestParseServiceFile_TypoInHost(t *testing.T) {
	dir := t.TempDir()
	// Simulate the hhttps:// typo in user-apis/v2.1/service.json
	writeFile(t, dir, "service.json", `{
		"openapi": "3.0.1",
		"info": {
			"title": "Users API",
			"version": "2.1",
			"host": "hhttps://dev-users-api.fintech.net"
		},
		"paths": {
			"/api/v2/users": {
				"get": {
					"summary": "Users-API-GetUsers",
					"description": "/v2/users"
				}
			}
		}
	}`)

	svc, err := config.ParseServiceFile(filepath.Join(dir, "service.json"), "user-apis", "v2.1", "fms")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if svc.Host != "https://dev-users-api.fintech.net" {
		t.Errorf("host = %q, want typo corrected", svc.Host)
	}
}

func TestParseServiceFile_WebSocket(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "service.json", `{
		"openapi": "3.0.1",
		"info": {
			"title": "AP API",
			"version": "2.0",
			"host": "wss://dev-ap-api.fintech.net"
		},
		"paths": {
			"/hubs/invalidinvoice": {
				"get": {
					"summary": "AP-API-WSS-SignalR-InvalidInvoice",
					"description": "/ap-api-wss/hubs/invalidinvoice"
				}
			}
		}
	}`)

	svc, err := config.ParseServiceFile(filepath.Join(dir, "service.json"), "wss-ap-apis", "v2", "fms")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if svc.Protocol != config.ProtocolWebSocket {
		t.Errorf("protocol = %v, want WebSocket", svc.Protocol)
	}
}

func TestParseServiceFile_PathParameters(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "service.json", `{
		"openapi": "3.0.4",
		"info": {
			"title": "Invoice API",
			"version": "v1.0",
			"host": "https://dev-invoice-api.app.fintech.com"
		},
		"paths": {
			"/api/v1/invoice/{invoiceId}/download": {
				"get": {
					"summary": "Invoice-API-Download",
					"description": "/v1/invoice/{invoiceId}/download"
				}
			}
		}
	}`)

	svc, err := config.ParseServiceFile(filepath.Join(dir, "service.json"), "invoice-apis", "v1", "fms")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(svc.Routes) != 1 {
		t.Fatalf("routes count = %d, want 1", len(svc.Routes))
	}
	r := svc.Routes[0]
	if r.GatewayPath != "/v1/invoice/{invoiceId}/download" {
		t.Errorf("gatewayPath = %q", r.GatewayPath)
	}
	if r.DownstreamPath != "/api/v1/invoice/{invoiceId}/download" {
		t.Errorf("downstreamPath = %q", r.DownstreamPath)
	}
}

func TestParsePluginsFile_WithPlugins(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "plugins.json", `{
		"service": {
			"plugins": [
				{"name": "auth-validator", "enabled": true, "alg": "RS256"}
			]
		},
		"routes": []
	}`)

	pc, err := config.ParsePluginsFile(filepath.Join(dir, "plugins.json"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pc.ServicePlugins) != 1 {
		t.Fatalf("service plugins count = %d, want 1", len(pc.ServicePlugins))
	}
	if pc.ServicePlugins[0].Name != "auth-validator" {
		t.Errorf("plugin name = %q", pc.ServicePlugins[0].Name)
	}
}

func TestParsePluginsFile_Missing(t *testing.T) {
	pc, err := config.ParsePluginsFile("/nonexistent/plugins.json")
	if err != nil {
		t.Fatalf("missing plugins.json should not error, got: %v", err)
	}
	if len(pc.ServicePlugins) != 0 {
		t.Errorf("expected empty plugins for missing file")
	}
}

// ---- Loader tests ----

func buildFixtureDir(t *testing.T) string {
	t.Helper()
	root := t.TempDir()

	type fixture struct {
		service  string
		version  string
		svcJSON  string
		plugJSON string
	}

	fixtures := []fixture{
		{
			service: "billing-apis",
			version: "v1",
			svcJSON: `{
				"openapi": "3.0.4",
				"info": {"title": "Billing API", "version": "v1.0", "host": "https://dev-billing-api.app.fintech.com"},
				"paths": {
					"/api/v1/billing/periods": {
						"post": {"summary": "FMS-billing-periods", "description": "/v1/billing/periods"}
					}
				}
			}`,
			plugJSON: `{"service": {"plugins": []}, "routes": []}`,
		},
		{
			service: "billing-apis",
			version: "v2",
			svcJSON: `{
				"openapi": "3.0.1",
				"info": {"title": "Billing API", "version": "2.0", "host": "https://dev-billing-api.app.fintech.com"},
				"paths": {
					"/api/v2/billing/summary": {
						"post": {"summary": "FMS-billing-summary-v2", "description": "/v2/billing/summary"}
					}
				}
			}`,
			plugJSON: `{"service": {"plugins": []}, "routes": []}`,
		},
		{
			service: "auth-apis",
			version: "v1",
			svcJSON: `{
				"swagger": "2.0",
				"info": {"title": "FMS.Auth.Api", "version": "v1", "host": "https://dev-auth-api.fintech.net/"},
				"paths": {
					"/api/v1/auth2/login": {
						"post": {"summary": "v1-auth2-login", "description": "/v1/auth2/login"}
					}
				}
			}`,
			plugJSON: `{"service": {"plugins": []}, "routes": []}`,
		},
	}

	for _, f := range fixtures {
		dir := filepath.Join(root, f.service, f.version)
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "service.json"), []byte(f.svcJSON), 0644); err != nil {
			t.Fatal(err)
		}
		if f.plugJSON != "" {
			if err := os.WriteFile(filepath.Join(dir, "plugins.json"), []byte(f.plugJSON), 0644); err != nil {
				t.Fatal(err)
			}
		}
	}

	return root
}

func TestLoad_BasicFixture(t *testing.T) {
	root := buildFixtureDir(t)
	cfg, err := config.Load(config.SingleWorkspace(root, "/fms"))
	if err != nil {
		t.Fatalf("Load error: %v", err)
	}

	if len(cfg.Services) != 3 {
		t.Errorf("services = %d, want 3", len(cfg.Services))
	}
	if len(cfg.Routes) != 3 {
		t.Errorf("routes = %d, want 3", len(cfg.Routes))
	}
	if cfg.PrefixMap["fms"] != "/fms" {
		t.Errorf("prefix = %q, want /fms", cfg.PrefixMap["fms"])
	}
	// Verify all routes have the workspace stamped.
	for _, r := range cfg.Routes {
		if r.Workspace != "fms" {
			t.Errorf("route %q workspace = %q, want fms", r.Name, r.Workspace)
		}
	}
}

func TestLoad_HostMap(t *testing.T) {
	root := buildFixtureDir(t)
	cfg, err := config.Load(config.SingleWorkspace(root, "/fms"))
	if err != nil {
		t.Fatal(err)
	}

	if host, ok := cfg.HostMap["fms:billing-apis"]; !ok || host != "https://dev-billing-api.app.fintech.com" {
		t.Errorf("billing-apis host = %q", host)
	}
	if host, ok := cfg.HostMap["fms:auth-apis"]; !ok || host != "https://dev-auth-api.fintech.net" {
		t.Errorf("auth-apis host = %q", host)
	}
}

func TestLoad_MultiWorkspace(t *testing.T) {
	fmsRoot := buildFixtureDir(t)

	// Build a second workspace directory.
	dpRoot := t.TempDir()
	dpDir := filepath.Join(dpRoot, "analytics-api", "v1")
	if err := os.MkdirAll(dpDir, 0755); err != nil {
		t.Fatal(err)
	}
	dpSvc := `{
		"openapi": "3.0.1",
		"info": {"title": "Analytics API", "version": "v1", "host": "https://dev-analytics-api.fintech.com"},
		"paths": {
			"/api/v1/analytics/reports": {
				"get": {"summary": "DP-analytics-reports", "description": "/v1/analytics/reports"}
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(dpDir, "service.json"), []byte(dpSvc), 0644); err != nil {
		t.Fatal(err)
	}

	workspaces := []config.WorkspaceConfig{
		{Name: "fms", Prefix: "/fms", ServicesDir: fmsRoot},
		{Name: "data-platform", Prefix: "/data-platform", ServicesDir: dpRoot},
	}
	cfg, err := config.Load(workspaces)
	if err != nil {
		t.Fatalf("Load error: %v", err)
	}

	if len(cfg.Workspaces) != 2 {
		t.Errorf("workspaces = %d, want 2", len(cfg.Workspaces))
	}
	if cfg.PrefixMap["fms"] != "/fms" {
		t.Errorf("fms prefix = %q", cfg.PrefixMap["fms"])
	}
	if cfg.PrefixMap["data-platform"] != "/data-platform" {
		t.Errorf("data-platform prefix = %q", cfg.PrefixMap["data-platform"])
	}

	// 3 fms routes + 1 data-platform route
	if len(cfg.Routes) != 4 {
		t.Errorf("total routes = %d, want 4", len(cfg.Routes))
	}

	// Verify workspace stamping.
	dpRoutes := 0
	for _, r := range cfg.Routes {
		if r.Workspace == "data-platform" {
			dpRoutes++
		}
	}
	if dpRoutes != 1 {
		t.Errorf("data-platform routes = %d, want 1", dpRoutes)
	}
}

func TestCompareVersions(t *testing.T) {
	// We test this indirectly: load two versions and confirm the last-wins ordering.
	root := t.TempDir()
	for _, v := range []string{"v1", "v1.1", "v2", "v2.1"} {
		dir := filepath.Join(root, "test-svc", v)
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		content := map[string]interface{}{
			"openapi": "3.0.1",
			"info":    map[string]string{"title": "Test", "version": v, "host": "https://example.com/" + v},
			"paths":   map[string]interface{}{},
		}
		b, _ := json.Marshal(content)
		if err := os.WriteFile(filepath.Join(dir, "service.json"), b, 0644); err != nil {
			t.Fatal(err)
		}
	}

	cfg, err := config.Load(config.SingleWorkspace(root, "/fms"))
	if err != nil {
		t.Fatal(err)
	}

	// The host map should end up with the last version (v2.1).
	if host := cfg.HostMap["fms:test-svc"]; host != "https://example.com/v2.1" {
		t.Errorf("host map should use last version, got %q", host)
	}
}
