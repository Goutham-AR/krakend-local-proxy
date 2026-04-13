package proxy

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/mux"
	"github.com/rs/zerolog/log"

	"krakend-local-proxy/internal/config"
	"krakend-local-proxy/internal/override"
)

// routeHandler builds an http.Handler for a single proxy route.
// It uses httputil.ReverseProxy with a Director that:
//  1. Resolves the effective downstream host (via override map).
//  2. Rewrites the URL path to the downstream path, substituting path parameters.
//  3. Preserves all query string parameters and request headers.
func routeHandler(route config.Route, overrides *override.Map) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Resolve the effective downstream host.
		effectiveHost := overrides.Resolve(route.Workspace, route.ServiceName, route.Host())

		// Parse target URL.
		target, err := url.Parse(effectiveHost)
		if err != nil {
			log.Error().Err(err).Str("host", effectiveHost).Msg("invalid downstream host")
			http.Error(w, "bad gateway configuration", http.StatusBadGateway)
			return
		}

		// Build the downstream path by substituting gorilla/mux path variables.
		vars := mux.Vars(r)
		downstreamPath := substitutePathParams(route.DownstreamPath, vars)

		proxy := &httputil.ReverseProxy{
			Director: func(req *http.Request) {
				req.URL.Scheme = target.Scheme
				req.URL.Host = target.Host
				req.URL.Path = downstreamPath
				req.Host = target.Host

				// Preserve original query string.
				// (already present on req.URL.RawQuery from the incoming request)

				// Remove hop-by-hop headers that must not be forwarded.
				req.Header.Del("X-Forwarded-For")
				if _, ok := req.Header["User-Agent"]; !ok {
					req.Header.Set("User-Agent", "")
				}
			},
			ModifyResponse: func(resp *http.Response) error {
				// Strip any CORS headers the downstream may return — the proxy's
				// corsMiddleware is the single source of truth for these headers.
				resp.Header.Del("Access-Control-Allow-Origin")
				resp.Header.Del("Access-Control-Allow-Methods")
				resp.Header.Del("Access-Control-Allow-Headers")
				resp.Header.Del("Access-Control-Expose-Headers")
				resp.Header.Del("Access-Control-Allow-Credentials")
				return nil
			},
			ErrorHandler: func(rw http.ResponseWriter, req *http.Request, err error) {
				log.Error().Err(err).
					Str("method", req.Method).
					Str("path", req.URL.Path).
					Str("downstream", effectiveHost+downstreamPath).
					Msg("proxy error")
				http.Error(rw, "bad gateway", http.StatusBadGateway)
			},
		}

		start := time.Now()
		proxy.ServeHTTP(w, r)

		log.Info().
			Str("method", r.Method).
			Str("gateway_path", r.URL.Path).
			Str("downstream", effectiveHost+downstreamPath).
			Str("service", route.ServiceName).
			Dur("duration", time.Since(start)).
			Msg("proxied request")
	})
}

// substitutePathParams replaces {paramName} placeholders in a path with
// the actual values captured by gorilla/mux.
func substitutePathParams(path string, vars map[string]string) string {
	for name, value := range vars {
		path = strings.ReplaceAll(path, "{"+name+"}", value)
	}
	return path
}
