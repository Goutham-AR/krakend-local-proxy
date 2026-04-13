package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gorilla/mux"
	"github.com/rs/zerolog/log"

	"krakend-local-proxy/internal/config"
	"krakend-local-proxy/internal/override"
)

// RouteInfo is used in the /__proxy/routes response.
type RouteInfo struct {
	Method         string `json:"method"`
	GatewayPath    string `json:"gateway_path"`
	DownstreamURL  string `json:"downstream_url"`
	ServiceName    string `json:"service_name"`
	Version        string `json:"version"`
	RouteName      string `json:"route_name"`
	OverrideActive bool   `json:"override_active"`
	Protocol       string `json:"protocol"`
	Workspace      string `json:"workspace"`
}

// Server holds the HTTP server and all routing state.
type Server struct {
	httpServer *http.Server
	handler    http.Handler
	routes     []RouteInfo
}

// Handler returns the root http.Handler (useful for testing with httptest.NewServer).
func (s *Server) Handler() http.Handler {
	return s.handler
}

// New creates a Server from a GatewayConfig and override Map.
// It registers all routes on a gorilla/mux router, wraps with CORS middleware,
// and adds the /__proxy/* utility endpoints.
func New(cfg *config.GatewayConfig, overrides *override.Map, port int) *Server {
	router := mux.NewRouter()
	var routeInfos []RouteInfo

	for _, route := range cfg.Routes {
		r := route // capture loop variable

		// Resolve the prefix for this route's workspace.
		prefix := cfg.PrefixMap[r.Workspace]

		// Build the full gateway path including the workspace prefix.
		fullGatewayPath := normalizePath(prefix + r.GatewayPath)

		effectiveHost := overrides.Resolve(r.Workspace, r.ServiceName, r.DownstreamHost)
		isOverridden := overrides.Has(r.Workspace, r.ServiceName)

		downstreamURL := effectiveHost + r.DownstreamPath

		info := RouteInfo{
			Method:         r.Method,
			GatewayPath:    fullGatewayPath,
			DownstreamURL:  downstreamURL,
			ServiceName:    r.ServiceName,
			Version:        r.Version,
			RouteName:      r.Name,
			OverrideActive: isOverridden,
			Protocol:       string(r.Protocol),
			Workspace:      r.Workspace,
		}
		routeInfos = append(routeInfos, info)

		// Register the route. WebSocket and HTTP share the same path registration;
		// the handler itself detects upgrade headers.
		if r.Protocol == config.ProtocolWebSocket {
			router.
				Handle(fullGatewayPath, wsHandler(r, overrides)).
				Methods(r.Method, http.MethodOptions)
		} else {
			router.
				Handle(fullGatewayPath, routeHandler(r, overrides)).
				Methods(r.Method, http.MethodOptions)
		}

		log.Debug().
			Str("workspace", r.Workspace).
			Str("method", r.Method).
			Str("gateway", fullGatewayPath).
			Str("downstream", downstreamURL).
			Str("service", r.ServiceName+"/"+r.Version).
			Msg("route registered")
	}

	// /__proxy/health — liveness probe.
	router.HandleFunc("/__proxy/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}).Methods(http.MethodGet)

	// /__proxy/routes — returns all registered routes as JSON.
	// Supports optional ?workspace=<name> query parameter for filtering.
	router.HandleFunc("/__proxy/routes", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		result := routeInfos
		if ws := r.URL.Query().Get("workspace"); ws != "" {
			var subset []RouteInfo
			for _, ri := range routeInfos {
				if ri.Workspace == ws {
					subset = append(subset, ri)
				}
			}
			result = subset
		}

		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		_ = enc.Encode(result)
	}).Methods(http.MethodGet)

	// Wrap the entire router with CORS middleware.
	handler := corsMiddleware(router)

	srv := &http.Server{
		Addr:         fmt.Sprintf(":%d", port),
		Handler:      handler,
		ReadTimeout:  120 * time.Second,
		WriteTimeout: 120 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	return &Server{
		httpServer: srv,
		handler:    handler,
		routes:     routeInfos,
	}
}

// Routes returns the list of all registered route infos (for dry-run and startup display).
func (s *Server) Routes() []RouteInfo {
	return s.routes
}

// Start begins serving HTTP requests and blocks until a SIGINT or SIGTERM
// signal is received, then performs a graceful shutdown.
func (s *Server) Start() error {
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	errCh := make(chan error, 1)
	go func() {
		log.Info().Str("addr", s.httpServer.Addr).Msg("server started")
		if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-stop:
		log.Info().Msg("shutdown signal received, draining connections…")
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := s.httpServer.Shutdown(ctx); err != nil {
			return fmt.Errorf("shutdown: %w", err)
		}
		log.Info().Msg("server stopped cleanly")
		return nil
	}
}

// normalizePath collapses consecutive slashes and ensures the path starts with /.
func normalizePath(p string) string {
	for strings.Contains(p, "//") {
		p = strings.ReplaceAll(p, "//", "/")
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return p
}
