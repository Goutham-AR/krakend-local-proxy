package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// rawServiceInfo covers the info block for both Swagger 2.0 and OpenAPI 3.0.x.
// The "host" field is a non-standard extension added to info by this config system.
type rawServiceInfo struct {
	Title   string `json:"title"`
	Version string `json:"version"`
	Host    string `json:"host"`
}

// rawPathItem represents a single path's operations (method → operation).
type rawPathItem map[string]rawOperation

// rawOperation represents the fields we care about on each HTTP operation.
type rawOperation struct {
	Summary     string `json:"summary"`
	Description string `json:"description"`
}

// rawServiceJSON is the minimal representation of a service.json file,
// compatible with both Swagger 2.0 and OpenAPI 3.0.x.
type rawServiceJSON struct {
	Swagger string                    `json:"swagger"`
	OpenAPI string                    `json:"openapi"`
	Info    rawServiceInfo            `json:"info"`
	Paths   map[string]rawPathItem    `json:"paths"`
}

// rawPluginEntry is a raw plugin config entry from plugins.json.
type rawPluginEntry map[string]interface{}

// rawRoutePlugin is a route-level plugin entry from plugins.json.
type rawRoutePlugin struct {
	RouteName string           `json:"route_name"`
	Plugins   []rawPluginEntry `json:"plugins"`
}

// rawPluginsJSON is the structure of a plugins.json file.
type rawPluginsJSON struct {
	Service struct {
		Plugins []rawPluginEntry `json:"plugins"`
	} `json:"service"`
	Routes []rawRoutePlugin `json:"routes"`
}

// ParseServiceFile parses a service.json file and returns a ServiceConfig.
// serviceName is the directory name (e.g., "billing-apis"),
// version is the version subdirectory name (e.g., "v1"),
// workspace is the workspace this service belongs to (e.g., "fms").
func ParseServiceFile(filePath, serviceName, version, workspace string) (*ServiceConfig, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", filePath, err)
	}

	var raw rawServiceJSON
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", filePath, err)
	}

	host := sanitizeHost(raw.Info.Host)
	if host == "" {
		return nil, fmt.Errorf("missing info.host in %s", filePath)
	}

	protocol := detectProtocol(host)

	svc := &ServiceConfig{
		Name:      serviceName,
		Version:   version,
		Title:     raw.Info.Title,
		Host:      host,
		Protocol:  protocol,
		Workspace: workspace,
	}

	for pathKey, pathItem := range raw.Paths {
		for method, op := range pathItem {
			// Skip non-HTTP method keys (e.g., "parameters", "summary" at path level).
			if !isHTTPMethod(method) {
				continue
			}

			if op.Summary == "" {
				continue
			}

			gatewayPath := op.Description
			if gatewayPath == "" {
				// Fall back to the path key if description is missing.
				gatewayPath = pathKey
			}

			// Normalize: ensure gateway path starts with /
			if !strings.HasPrefix(gatewayPath, "/") {
				gatewayPath = "/" + gatewayPath
			}

			svc.Routes = append(svc.Routes, Route{
				Name:           op.Summary,
				GatewayPath:    gatewayPath,
				DownstreamPath: pathKey,
				Method:         strings.ToUpper(method),
				ServiceName:    serviceName,
				Version:        version,
				DownstreamHost: host,
				Protocol:       protocol,
				Workspace:      workspace,
			})
		}
	}

	return svc, nil
}

// ParsePluginsFile parses a plugins.json file and returns a PluginConfig.
// Returns a default empty config if the file does not exist.
func ParsePluginsFile(filePath string) (PluginConfig, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return PluginConfig{}, nil
		}
		return PluginConfig{}, fmt.Errorf("reading %s: %w", filePath, err)
	}

	var raw rawPluginsJSON
	if err := json.Unmarshal(data, &raw); err != nil {
		return PluginConfig{}, fmt.Errorf("parsing %s: %w", filePath, err)
	}

	pc := PluginConfig{}

	for _, entry := range raw.Service.Plugins {
		pe := rawPluginEntryToPluginEntry(entry)
		pc.ServicePlugins = append(pc.ServicePlugins, pe)
	}

	for _, rp := range raw.Routes {
		var plugins []PluginEntry
		for _, entry := range rp.Plugins {
			plugins = append(plugins, rawPluginEntryToPluginEntry(entry))
		}
		pc.RoutePlugins = append(pc.RoutePlugins, RoutePlugin{
			RouteName: rp.RouteName,
			Plugins:   plugins,
		})
	}

	return pc, nil
}

// sanitizeHost cleans up known issues in host values.
func sanitizeHost(host string) string {
	// Fix the double-h typo found in user-apis/v2.1/service.json: "hhttps://"
	host = strings.TrimSpace(host)
	for strings.HasPrefix(host, "hh") {
		host = host[1:]
	}
	// Remove trailing slashes for consistent URL joining.
	host = strings.TrimRight(host, "/")
	return host
}

// detectProtocol returns WebSocket for wss:// hosts, HTTP otherwise.
func detectProtocol(host string) Protocol {
	lower := strings.ToLower(host)
	if strings.HasPrefix(lower, "wss://") || strings.HasPrefix(lower, "ws://") {
		return ProtocolWebSocket
	}
	return ProtocolHTTP
}

// isHTTPMethod returns true if the string is a valid HTTP method name.
func isHTTPMethod(s string) bool {
	switch strings.ToUpper(s) {
	case "GET", "POST", "PUT", "DELETE", "PATCH", "HEAD", "OPTIONS":
		return true
	}
	return false
}

// rawPluginEntryToPluginEntry converts a raw map to a typed PluginEntry.
func rawPluginEntryToPluginEntry(entry rawPluginEntry) PluginEntry {
	pe := PluginEntry{Config: make(map[string]interface{})}
	for k, v := range entry {
		switch k {
		case "name":
			if s, ok := v.(string); ok {
				pe.Name = s
			}
		case "enabled":
			if b, ok := v.(bool); ok {
				pe.Enabled = b
			}
		default:
			pe.Config[k] = v
		}
	}
	return pe
}
