package override

import (
	"fmt"
	"net/url"
	"strings"
)

// Map holds service-name → local-URL overrides, supporting both global and
// workspace-scoped entries.
//
// Override string formats:
//   - "service-name=http://host:port"         — global (applies to all workspaces)
//   - "workspace:service-name=http://host:port" — scoped (applies only to that workspace)
//
// Resolution order: workspace-scoped → global → original downstream host.
type Map struct {
	global map[string]string            // service-name → host
	scoped map[string]map[string]string // workspace → service-name → host
}

// New creates a new Map from a slice of override strings provided via --override.
func New(overrides []string) (*Map, error) {
	m := &Map{
		global: make(map[string]string),
		scoped: make(map[string]map[string]string),
	}
	for _, o := range overrides {
		parts := strings.SplitN(o, "=", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid override %q: expected format [workspace:]service-name=http://host:port", o)
		}
		key := strings.TrimSpace(parts[0])
		rawURL := strings.TrimSpace(parts[1])

		if key == "" {
			return nil, fmt.Errorf("invalid override %q: service name is empty", o)
		}

		parsed, err := url.Parse(rawURL)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return nil, fmt.Errorf("invalid override URL %q for %q: must be http:// or https:// with a host", rawURL, key)
		}

		// Normalize: strip trailing slash.
		normalizedURL := strings.TrimRight(rawURL, "/")

		// Check for workspace-scoped format: "workspace:service-name"
		if colonIdx := strings.Index(key, ":"); colonIdx >= 0 {
			workspace := key[:colonIdx]
			serviceName := key[colonIdx+1:]
			if workspace == "" || serviceName == "" {
				return nil, fmt.Errorf("invalid override %q: both workspace and service name must be non-empty", o)
			}
			if m.scoped[workspace] == nil {
				m.scoped[workspace] = make(map[string]string)
			}
			m.scoped[workspace][serviceName] = normalizedURL
		} else {
			m.global[key] = normalizedURL
		}
	}
	return m, nil
}

// Resolve returns the effective downstream host for a service.
// Resolution order: workspace-scoped override → global override → originalHost.
func (m *Map) Resolve(workspace, serviceName, originalHost string) string {
	if m == nil {
		return originalHost
	}
	// Workspace-scoped takes precedence.
	if wsMap, ok := m.scoped[workspace]; ok {
		if host, ok := wsMap[serviceName]; ok {
			return host
		}
	}
	// Fall back to global override.
	if host, ok := m.global[serviceName]; ok {
		return host
	}
	return originalHost
}

// Has reports whether any override (scoped or global) exists for the given service.
func (m *Map) Has(workspace, serviceName string) bool {
	if m == nil {
		return false
	}
	if wsMap, ok := m.scoped[workspace]; ok {
		if _, ok := wsMap[serviceName]; ok {
			return true
		}
	}
	_, ok := m.global[serviceName]
	return ok
}

// All returns a merged map of all override entries. Scoped entries are keyed
// as "workspace:service-name"; global entries use just "service-name".
func (m *Map) All() map[string]string {
	result := make(map[string]string, len(m.global))
	for k, v := range m.global {
		result[k] = v
	}
	for ws, wsMap := range m.scoped {
		for svc, host := range wsMap {
			result[ws+":"+svc] = host
		}
	}
	return result
}
