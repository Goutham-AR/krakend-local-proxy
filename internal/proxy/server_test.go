package proxy_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"

	"krakend-local-proxy/internal/config"
	"krakend-local-proxy/internal/override"
	"krakend-local-proxy/internal/proxy"
)

// fmsCfg is a helper that wraps routes into a minimal single-workspace GatewayConfig.
func fmsCfg(routes []config.Route, hostMap map[string]string) *config.GatewayConfig {
	return &config.GatewayConfig{
		Workspaces: []config.WorkspaceConfig{{Name: "fms", Prefix: "/fms", ServicesDir: "."}},
		PrefixMap:  map[string]string{"fms": "/fms"},
		Routes:     routes,
		HostMap:    hostMap,
	}
}

// buildTestConfig creates a minimal GatewayConfig pointing to a test HTTP server.
func buildTestConfig(t *testing.T, downstreamURL, prefix string) (*config.GatewayConfig, *httptest.Server) {
	t.Helper()

	var received struct {
		method string
		path   string
		query  string
		header string
	}

	downstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received.method = r.Method
		received.path = r.URL.Path
		received.query = r.URL.RawQuery
		received.header = r.Header.Get("X-Test-Header")
		w.Header().Set("X-Downstream-Header", "present")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(downstream.Close)

	_ = received // suppress unused warning; used via closure

	routes := []config.Route{
		{
			Name:           "TestRoute",
			GatewayPath:    "/v1/test",
			DownstreamPath: "/api/v1/test",
			Method:         "GET",
			ServiceName:    "test-svc",
			Version:        "v1",
			DownstreamHost: downstream.URL,
			Protocol:       config.ProtocolHTTP,
			Workspace:      "fms",
		},
		{
			Name:           "TestPostRoute",
			GatewayPath:    "/v1/test",
			DownstreamPath: "/api/v1/test",
			Method:         "POST",
			ServiceName:    "test-svc",
			Version:        "v1",
			DownstreamHost: downstream.URL,
			Protocol:       config.ProtocolHTTP,
			Workspace:      "fms",
		},
		{
			Name:           "TestParamRoute",
			GatewayPath:    "/v1/items/{itemId}",
			DownstreamPath: "/api/v1/items/{itemId}",
			Method:         "GET",
			ServiceName:    "test-svc",
			Version:        "v1",
			DownstreamHost: downstream.URL,
			Protocol:       config.ProtocolHTTP,
			Workspace:      "fms",
		},
	}

	cfg := &config.GatewayConfig{
		Workspaces: []config.WorkspaceConfig{{Name: "fms", Prefix: prefix, ServicesDir: "."}},
		PrefixMap:  map[string]string{"fms": prefix},
		Routes:     routes,
		HostMap:    map[string]string{"fms:test-svc": downstream.URL},
	}

	return cfg, downstream
}

func TestProxy_BasicRequest(t *testing.T) {
	var receivedPath string
	downstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(downstream.Close)

	routes := []config.Route{{
		Name: "Test", GatewayPath: "/v1/billing/periods",
		DownstreamPath: "/api/v1/billing/periods",
		Method: "POST", ServiceName: "billing-apis", Version: "v1",
		DownstreamHost: downstream.URL, Protocol: config.ProtocolHTTP,
		Workspace: "fms",
	}}
	cfg := fmsCfg(routes, map[string]string{})
	overrides, _ := override.New(nil)
	srv := proxy.New(cfg, overrides, 0)

	// Use the server's router via httptest.
	ts := httptest.NewServer(extractHandler(t, srv))
	t.Cleanup(ts.Close)

	resp, err := http.Post(ts.URL+"/fms/v1/billing/periods", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatalf("request error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}
	if receivedPath != "/api/v1/billing/periods" {
		t.Errorf("downstream received path = %q, want /api/v1/billing/periods", receivedPath)
	}
}

func TestProxy_PathParameters(t *testing.T) {
	var receivedPath string
	downstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(downstream.Close)

	routes := []config.Route{{
		Name: "InvoiceDownload", GatewayPath: "/v1/invoice/{invoiceId}/download",
		DownstreamPath: "/api/v1/invoice/{invoiceId}/download",
		Method: "GET", ServiceName: "invoice-apis", Version: "v1",
		DownstreamHost: downstream.URL, Protocol: config.ProtocolHTTP,
		Workspace: "fms",
	}}
	cfg := fmsCfg(routes, map[string]string{})
	overrides, _ := override.New(nil)
	srv := proxy.New(cfg, overrides, 0)

	ts := httptest.NewServer(extractHandler(t, srv))
	t.Cleanup(ts.Close)

	resp, err := http.Get(ts.URL + "/fms/v1/invoice/INV-123/download")
	if err != nil {
		t.Fatalf("request error: %v", err)
	}
	defer resp.Body.Close()

	if receivedPath != "/api/v1/invoice/INV-123/download" {
		t.Errorf("downstream path = %q, want /api/v1/invoice/INV-123/download", receivedPath)
	}
}

func TestProxy_QueryStringForwarded(t *testing.T) {
	var receivedQuery string
	downstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedQuery = r.URL.RawQuery
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(downstream.Close)

	routes := []config.Route{{
		Name: "Search", GatewayPath: "/v1/search",
		DownstreamPath: "/api/v1/search",
		Method: "GET", ServiceName: "search-svc", Version: "v1",
		DownstreamHost: downstream.URL, Protocol: config.ProtocolHTTP,
		Workspace: "fms",
	}}
	cfg := fmsCfg(routes, map[string]string{})
	overrides, _ := override.New(nil)
	srv := proxy.New(cfg, overrides, 0)

	ts := httptest.NewServer(extractHandler(t, srv))
	t.Cleanup(ts.Close)

	resp, err := http.Get(ts.URL + "/fms/v1/search?q=test&page=2")
	if err != nil {
		t.Fatalf("request error: %v", err)
	}
	defer resp.Body.Close()

	if receivedQuery != "q=test&page=2" {
		t.Errorf("query = %q, want q=test&page=2", receivedQuery)
	}
}

func TestProxy_HeadersForwarded(t *testing.T) {
	var receivedAuth string
	downstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(downstream.Close)

	routes := []config.Route{{
		Name: "Auth", GatewayPath: "/v1/protected",
		DownstreamPath: "/api/v1/protected",
		Method: "GET", ServiceName: "svc", Version: "v1",
		DownstreamHost: downstream.URL, Protocol: config.ProtocolHTTP,
		Workspace: "fms",
	}}
	cfg := fmsCfg(routes, map[string]string{})
	overrides, _ := override.New(nil)
	srv := proxy.New(cfg, overrides, 0)

	ts := httptest.NewServer(extractHandler(t, srv))
	t.Cleanup(ts.Close)

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/fms/v1/protected", nil)
	req.Header.Set("Authorization", "Bearer test-token")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request error: %v", err)
	}
	defer resp.Body.Close()

	if receivedAuth != "Bearer test-token" {
		t.Errorf("Authorization header = %q, want Bearer test-token", receivedAuth)
	}
}

func TestProxy_CORSHeaders(t *testing.T) {
	downstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(downstream.Close)

	routes := []config.Route{{
		Name: "CORSTest", GatewayPath: "/v1/cors",
		DownstreamPath: "/api/v1/cors",
		Method: "GET", ServiceName: "svc", Version: "v1",
		DownstreamHost: downstream.URL, Protocol: config.ProtocolHTTP,
		Workspace: "fms",
	}}
	cfg := fmsCfg(routes, map[string]string{})
	overrides, _ := override.New(nil)
	srv := proxy.New(cfg, overrides, 0)

	ts := httptest.NewServer(extractHandler(t, srv))
	t.Cleanup(ts.Close)

	resp, err := http.Get(ts.URL + "/fms/v1/cors")
	if err != nil {
		t.Fatalf("request error: %v", err)
	}
	defer resp.Body.Close()

	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("CORS Allow-Origin = %q, want *", got)
	}
}

func TestProxy_OPTIONSPreflight(t *testing.T) {
	routes := []config.Route{{
		Name: "CORS", GatewayPath: "/v1/anything",
		DownstreamPath: "/api/v1/anything",
		Method: "POST", ServiceName: "svc", Version: "v1",
		DownstreamHost: "http://localhost:9999", Protocol: config.ProtocolHTTP,
		Workspace: "fms",
	}}
	cfg := fmsCfg(routes, map[string]string{})
	overrides, _ := override.New(nil)
	srv := proxy.New(cfg, overrides, 0)

	ts := httptest.NewServer(extractHandler(t, srv))
	t.Cleanup(ts.Close)

	req, _ := http.NewRequest(http.MethodOptions, ts.URL+"/fms/v1/anything", nil)
	req.Header.Set("Origin", "http://localhost:3000")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("OPTIONS status = %d, want 200", resp.StatusCode)
	}
}

func TestProxy_HealthEndpoint(t *testing.T) {
	cfg := fmsCfg(nil, map[string]string{})
	overrides, _ := override.New(nil)
	srv := proxy.New(cfg, overrides, 0)

	ts := httptest.NewServer(extractHandler(t, srv))
	t.Cleanup(ts.Close)

	resp, err := http.Get(ts.URL + "/__proxy/health")
	if err != nil {
		t.Fatalf("request error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("health status = %d, want 200", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), "ok") {
		t.Errorf("health body = %q, want to contain 'ok'", string(body))
	}
}

func TestProxy_RoutesEndpoint(t *testing.T) {
	routes := []config.Route{{
		Name: "TestRoute", GatewayPath: "/v1/test",
		DownstreamPath: "/api/v1/test",
		Method: "GET", ServiceName: "test-svc", Version: "v1",
		DownstreamHost: "https://example.com", Protocol: config.ProtocolHTTP,
		Workspace: "fms",
	}}
	cfg := fmsCfg(routes, map[string]string{})
	overrides, _ := override.New(nil)
	srv := proxy.New(cfg, overrides, 0)

	ts := httptest.NewServer(extractHandler(t, srv))
	t.Cleanup(ts.Close)

	resp, err := http.Get(ts.URL + "/__proxy/routes")
	if err != nil {
		t.Fatalf("request error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("routes status = %d, want 200", resp.StatusCode)
	}

	var result []map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if len(result) != 1 {
		t.Errorf("routes count = %d, want 1", len(result))
	}
	if result[0]["route_name"] != "TestRoute" {
		t.Errorf("route name = %v", result[0]["route_name"])
	}
	if result[0]["workspace"] != "fms" {
		t.Errorf("workspace = %v, want fms", result[0]["workspace"])
	}
}

func TestProxy_RoutesEndpoint_WorkspaceFilter(t *testing.T) {
	routes := []config.Route{
		{
			Name: "FmsRoute", GatewayPath: "/v1/test",
			DownstreamPath: "/api/v1/test",
			Method: "GET", ServiceName: "svc", Version: "v1",
			DownstreamHost: "https://example.com", Protocol: config.ProtocolHTTP,
			Workspace: "fms",
		},
		{
			Name: "DpRoute", GatewayPath: "/v1/report",
			DownstreamPath: "/api/v1/report",
			Method: "GET", ServiceName: "dp-svc", Version: "v1",
			DownstreamHost: "https://dp.example.com", Protocol: config.ProtocolHTTP,
			Workspace: "data-platform",
		},
	}
	cfg := &config.GatewayConfig{
		Workspaces: []config.WorkspaceConfig{
			{Name: "fms", Prefix: "/fms", ServicesDir: "."},
			{Name: "data-platform", Prefix: "/data-platform", ServicesDir: "."},
		},
		PrefixMap: map[string]string{"fms": "/fms", "data-platform": "/data-platform"},
		Routes:    routes,
		HostMap:   map[string]string{},
	}
	overrides, _ := override.New(nil)
	srv := proxy.New(cfg, overrides, 0)

	ts := httptest.NewServer(extractHandler(t, srv))
	t.Cleanup(ts.Close)

	resp, err := http.Get(ts.URL + "/__proxy/routes?workspace=fms")
	if err != nil {
		t.Fatalf("request error: %v", err)
	}
	defer resp.Body.Close()

	var result []map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if len(result) != 1 {
		t.Errorf("filtered routes = %d, want 1", len(result))
	}
	if result[0]["workspace"] != "fms" {
		t.Errorf("workspace = %v, want fms", result[0]["workspace"])
	}
}

func TestProxy_UnknownPath_Returns404(t *testing.T) {
	cfg := fmsCfg(nil, map[string]string{})
	overrides, _ := override.New(nil)
	srv := proxy.New(cfg, overrides, 0)

	ts := httptest.NewServer(extractHandler(t, srv))
	t.Cleanup(ts.Close)

	resp, err := http.Get(ts.URL + "/fms/v99/nonexistent")
	if err != nil {
		t.Fatalf("request error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound && resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 404 or 405", resp.StatusCode)
	}
}

func TestProxy_HostOverride(t *testing.T) {
	var receivedByOverride bool
	overrideServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedByOverride = true
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(overrideServer.Close)

	routes := []config.Route{{
		Name: "BillingRoute", GatewayPath: "/v1/billing",
		DownstreamPath: "/api/v1/billing",
		Method: "GET", ServiceName: "billing-apis", Version: "v1",
		DownstreamHost: "https://dev-billing-api.app.fintech.com",
		Protocol:       config.ProtocolHTTP,
		Workspace:      "fms",
	}}
	cfg := fmsCfg(routes, map[string]string{})
	overrides, _ := override.New([]string{"billing-apis=" + overrideServer.URL})
	srv := proxy.New(cfg, overrides, 0)

	ts := httptest.NewServer(extractHandler(t, srv))
	t.Cleanup(ts.Close)

	resp, err := http.Get(ts.URL + "/fms/v1/billing")
	if err != nil {
		t.Fatalf("request error: %v", err)
	}
	defer resp.Body.Close()

	if !receivedByOverride {
		t.Error("request should have been routed to override server, but was not")
	}
}

func TestProxy_ScopedHostOverride(t *testing.T) {
	var receivedByScoped bool
	scopedServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedByScoped = true
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(scopedServer.Close)

	globalServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedByScoped = false // should not be hit
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(globalServer.Close)

	routes := []config.Route{{
		Name: "BillingRoute", GatewayPath: "/v1/billing",
		DownstreamPath: "/api/v1/billing",
		Method: "GET", ServiceName: "billing-apis", Version: "v1",
		DownstreamHost: "https://dev-billing-api.app.fintech.com",
		Protocol:       config.ProtocolHTTP,
		Workspace:      "fms",
	}}
	cfg := fmsCfg(routes, map[string]string{})
	// Scoped override for "fms" should take precedence over global.
	overrides, _ := override.New([]string{
		"billing-apis=" + globalServer.URL,
		"fms:billing-apis=" + scopedServer.URL,
	})
	srv := proxy.New(cfg, overrides, 0)

	ts := httptest.NewServer(extractHandler(t, srv))
	t.Cleanup(ts.Close)

	resp, err := http.Get(ts.URL + "/fms/v1/billing")
	if err != nil {
		t.Fatalf("request error: %v", err)
	}
	defer resp.Body.Close()

	if !receivedByScoped {
		t.Error("scoped override should have won; scoped server was not hit")
	}
}

// TestProxy_WebSocket tests that WebSocket connections are proxied bidirectionally.
func TestProxy_WebSocket(t *testing.T) {
	var wsUpgraderServer = websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}

	downstreamWS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := wsUpgraderServer.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		// Echo messages back.
		for {
			mt, msg, err := conn.ReadMessage()
			if err != nil {
				break
			}
			if err := conn.WriteMessage(mt, append([]byte("echo:"), msg...)); err != nil {
				break
			}
		}
	}))
	t.Cleanup(downstreamWS.Close)

	routes := []config.Route{{
		Name: "WSHub", GatewayPath: "/hubs/test",
		DownstreamPath: "/hubs/test",
		Method: "GET", ServiceName: "wss-svc", Version: "v2",
		DownstreamHost: downstreamWS.URL,
		Protocol:       config.ProtocolWebSocket,
		Workspace:      "fms",
	}}
	cfg := fmsCfg(routes, map[string]string{})
	overrides, _ := override.New(nil)
	srv := proxy.New(cfg, overrides, 0)

	ts := httptest.NewServer(extractHandler(t, srv))
	t.Cleanup(ts.Close)

	// Connect to proxy via WebSocket.
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/fms/hubs/test"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial proxy: %v", err)
	}
	defer conn.Close()

	msg := []byte("hello")
	if err := conn.WriteMessage(websocket.TextMessage, msg); err != nil {
		t.Fatalf("write: %v", err)
	}
	_, received, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(received) != "echo:hello" {
		t.Errorf("received = %q, want echo:hello", string(received))
	}
}

// extractHandler is a test helper that retrieves the underlying http.Handler
// from a Server by accessing the Routes method (server must expose its handler).
// Since the Server doesn't export its http.Handler directly, we access it via
// a test-only method added to the Server.
func extractHandler(t *testing.T, srv *proxy.Server) http.Handler {
	t.Helper()
	return srv.Handler()
}
