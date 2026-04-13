package proxy

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/mux"
	"github.com/gorilla/websocket"
	"github.com/rs/zerolog/log"

	"krakend-local-proxy/internal/config"
	"krakend-local-proxy/internal/override"
)

var wsUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		// Allow all origins for local development.
		return true
	},
	HandshakeTimeout: 10 * time.Second,
}

// wsHandler returns an http.Handler that proxies WebSocket connections
// (including SignalR hubs) to the downstream service.
func wsHandler(route config.Route, overrides *override.Map) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !websocket.IsWebSocketUpgrade(r) {
			// If this is not a WebSocket upgrade, fall back to regular HTTP proxy
			// (SignalR negotiate endpoint uses plain HTTP).
			routeHandler(route, overrides).ServeHTTP(w, r)
			return
		}

		// Resolve the effective downstream host.
		effectiveHost := overrides.Resolve(route.Workspace, route.ServiceName, route.DownstreamHost)

		// Build the downstream WebSocket URL.
		vars := mux.Vars(r)
		downstreamPath := substitutePathParams(route.DownstreamPath, vars)

		downstreamURL := buildWSURL(effectiveHost, downstreamPath)
		if downstreamURL == "" {
			http.Error(w, "invalid downstream WebSocket URL", http.StatusBadGateway)
			return
		}

		// Add original query parameters.
		if r.URL.RawQuery != "" {
			downstreamURL += "?" + r.URL.RawQuery
		}

		// Forward relevant request headers to the downstream.
		reqHeader := http.Header{}
		for _, h := range []string{"Authorization", "Cookie", "X-Request-Id"} {
			if v := r.Header.Get(h); v != "" {
				reqHeader.Set(h, v)
			}
		}

		// Connect to the downstream WebSocket server.
		dialer := websocket.Dialer{
			HandshakeTimeout: 10 * time.Second,
		}
		downstreamConn, resp, err := dialer.Dial(downstreamURL, reqHeader)
		if err != nil {
			log.Error().Err(err).
				Str("downstream_url", downstreamURL).
				Msg("websocket: failed to dial downstream")
			if resp != nil {
				http.Error(w, "upstream WebSocket connection failed", resp.StatusCode)
			} else {
				http.Error(w, "upstream WebSocket connection failed", http.StatusBadGateway)
			}
			return
		}
		defer downstreamConn.Close()

		// Upgrade the client connection.
		clientConn, err := wsUpgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Error().Err(err).Msg("websocket: failed to upgrade client connection")
			return
		}
		defer clientConn.Close()

		log.Info().
			Str("gateway_path", r.URL.Path).
			Str("downstream", downstreamURL).
			Str("service", route.ServiceName).
			Msg("websocket connection established")

		// Bidirectional copy between client and downstream.
		done := make(chan struct{}, 2)

		go copyWS(clientConn, downstreamConn, done)
		go copyWS(downstreamConn, clientConn, done)

		<-done
		log.Debug().Str("service", route.ServiceName).Msg("websocket connection closed")
	})
}

// copyWS reads messages from src and writes them to dst until an error occurs.
func copyWS(dst, src *websocket.Conn, done chan struct{}) {
	defer func() { done <- struct{}{} }()
	for {
		msgType, msg, err := src.ReadMessage()
		if err != nil {
			break
		}
		if err := dst.WriteMessage(msgType, msg); err != nil {
			break
		}
	}
}

// buildWSURL converts an effective host URL (http:// or wss://) and path
// into a proper wss:// or ws:// URL for dialing.
func buildWSURL(host, path string) string {
	parsed, err := url.Parse(host)
	if err != nil {
		return ""
	}

	scheme := parsed.Scheme
	switch strings.ToLower(scheme) {
	case "https":
		scheme = "wss"
	case "http":
		scheme = "ws"
	case "wss", "ws":
		// already correct
	default:
		scheme = "wss"
	}

	return scheme + "://" + parsed.Host + path
}
