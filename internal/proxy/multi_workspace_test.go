package proxy_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"krakend-local-proxy/internal/config"
	"krakend-local-proxy/internal/override"
	"krakend-local-proxy/internal/proxy"
)

// TestProxy_MultiWorkspace verifies that routes from two different workspaces
// are registered under their respective prefixes and routed to the correct downstreams.
func TestProxy_MultiWorkspace(t *testing.T) {
	var hitFMS, hitDP bool

	fmsDownstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hitFMS = true
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(fmsDownstream.Close)

	dpDownstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hitDP = true
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(dpDownstream.Close)

	cfg := &config.GatewayConfig{
		Workspaces: []config.WorkspaceConfig{
			{Name: "fms", Prefix: "/fms", ServicesDir: "."},
			{Name: "data-platform", Prefix: "/data-platform", ServicesDir: "."},
		},
		PrefixMap: map[string]string{
			"fms":           "/fms",
			"data-platform": "/data-platform",
		},
		Routes: []config.Route{
			{
				Name: "FmsBilling", GatewayPath: "/v1/billing/periods",
				DownstreamPath: "/api/v1/billing/periods",
				Method: "GET", ServiceName: "billing-apis", Version: "v1",
				DownstreamHost: fmsDownstream.URL,
				Protocol:       config.ProtocolHTTP,
				Workspace:      "fms",
			},
			{
				Name: "DpReports", GatewayPath: "/v1/reports",
				DownstreamPath: "/api/v1/reports",
				Method: "GET", ServiceName: "analytics-api", Version: "v1",
				DownstreamHost: dpDownstream.URL,
				Protocol:       config.ProtocolHTTP,
				Workspace:      "data-platform",
			},
		},
		HostMap: map[string]string{},
	}

	overrides, _ := override.New(nil)
	srv := proxy.New(cfg, overrides, 0)

	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	// Hit the FMS workspace route.
	resp, err := http.Get(ts.URL + "/fms/v1/billing/periods")
	if err != nil {
		t.Fatalf("fms request error: %v", err)
	}
	resp.Body.Close()

	if !hitFMS {
		t.Error("FMS downstream was not hit")
	}
	if hitDP {
		t.Error("data-platform downstream should not have been hit for fms request")
	}

	hitFMS = false

	// Hit the data-platform workspace route.
	resp, err = http.Get(ts.URL + "/data-platform/v1/reports")
	if err != nil {
		t.Fatalf("data-platform request error: %v", err)
	}
	resp.Body.Close()

	if !hitDP {
		t.Error("data-platform downstream was not hit")
	}
	if hitFMS {
		t.Error("fms downstream should not have been hit for data-platform request")
	}
}

// TestProxy_MultiWorkspace_CrossWorkspaceOverride verifies that a workspace-scoped
// override only affects routes in the targeted workspace, not routes in another workspace
// that share the same service name.
func TestProxy_MultiWorkspace_CrossWorkspaceOverride(t *testing.T) {
	// Both workspaces have a service named "auth-apis" pointing to different downstreams.
	fmsAuth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot) // 418 = "I'm the FMS auth server"
	}))
	t.Cleanup(fmsAuth.Close)

	dpAuth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted) // 202 = "I'm the DP auth server"
	}))
	t.Cleanup(dpAuth.Close)

	// The local override only targets fms:auth-apis.
	localAuth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated) // 201 = "I'm the local override"
	}))
	t.Cleanup(localAuth.Close)

	cfg := &config.GatewayConfig{
		Workspaces: []config.WorkspaceConfig{
			{Name: "fms", Prefix: "/fms", ServicesDir: "."},
			{Name: "data-platform", Prefix: "/data-platform", ServicesDir: "."},
		},
		PrefixMap: map[string]string{
			"fms":           "/fms",
			"data-platform": "/data-platform",
		},
		Routes: []config.Route{
			{
				Name: "FmsAuth", GatewayPath: "/v1/auth/login",
				DownstreamPath: "/api/v1/auth/login",
				Method: "POST", ServiceName: "auth-apis", Version: "v1",
				DownstreamHost: fmsAuth.URL,
				Protocol:       config.ProtocolHTTP,
				Workspace:      "fms",
			},
			{
				Name: "DpAuth", GatewayPath: "/v1/auth/login",
				DownstreamPath: "/api/v1/auth/login",
				Method: "POST", ServiceName: "auth-apis", Version: "v1",
				DownstreamHost: dpAuth.URL,
				Protocol:       config.ProtocolHTTP,
				Workspace:      "data-platform",
			},
		},
		HostMap: map[string]string{},
	}

	// Scoped override for fms only.
	overrides, err := override.New([]string{"fms:auth-apis=" + localAuth.URL})
	if err != nil {
		t.Fatalf("override.New: %v", err)
	}

	srv := proxy.New(cfg, overrides, 0)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	// FMS route should go to the local override (201).
	resp, err := http.Post(ts.URL+"/fms/v1/auth/login", "application/json", nil)
	if err != nil {
		t.Fatalf("fms auth request error: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Errorf("fms auth status = %d, want 201 (local override)", resp.StatusCode)
	}

	// data-platform route should still go to dpAuth (202), NOT the local override.
	resp, err = http.Post(ts.URL+"/data-platform/v1/auth/login", "application/json", nil)
	if err != nil {
		t.Fatalf("dp auth request error: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Errorf("data-platform auth status = %d, want 202 (dp downstream, not override)", resp.StatusCode)
	}
}
