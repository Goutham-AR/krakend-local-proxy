package config

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rs/zerolog/log"
)

// Load walks all provided workspace service directories, parses every
// service.json + plugins.json it finds, and returns a fully populated
// GatewayConfig ready for the proxy server.
//
// Use SingleWorkspace() to build the slice from legacy --config/--prefix flags.
func Load(workspaces []WorkspaceConfig) (*GatewayConfig, error) {
	cfg := &GatewayConfig{
		Workspaces: workspaces,
		PrefixMap:  make(map[string]string, len(workspaces)),
		HostMap:    make(map[string]string),
	}

	for _, ws := range workspaces {
		cfg.PrefixMap[ws.Name] = ws.Prefix
		if err := loadWorkspace(cfg, ws); err != nil {
			return nil, fmt.Errorf("workspace %q: %w", ws.Name, err)
		}
	}

	log.Info().
		Int("workspaces", len(workspaces)).
		Int("services", len(cfg.Services)).
		Int("routes", len(cfg.Routes)).
		Msg("configuration loaded")

	return cfg, nil
}

// loadWorkspace walks a single workspace's services directory and appends all
// discovered services and routes into cfg.
//
// Expected directory layout:
//
//	<ws.ServicesDir>/
//	  <service-name>/
//	    <version>/
//	      service.json
//	      plugins.json   (optional)
func loadWorkspace(cfg *GatewayConfig, ws WorkspaceConfig) error {
	entries, err := os.ReadDir(ws.ServicesDir)
	if err != nil {
		return fmt.Errorf("reading services directory %q: %w", ws.ServicesDir, err)
	}

	// Track gateway paths per method within this workspace for duplicate detection.
	seen := make(map[string]string) // "METHOD /path" → "service/version"

	for _, serviceEntry := range entries {
		if !serviceEntry.IsDir() {
			continue
		}
		serviceName := serviceEntry.Name()
		servicePath := filepath.Join(ws.ServicesDir, serviceName)

		versionEntries, err := os.ReadDir(servicePath)
		if err != nil {
			log.Warn().Err(err).Str("workspace", ws.Name).Str("service", serviceName).Msg("cannot read service directory, skipping")
			continue
		}

		// Collect and sort version directory names naturally.
		var versions []string
		for _, ve := range versionEntries {
			if ve.IsDir() {
				versions = append(versions, ve.Name())
			}
		}
		sort.Slice(versions, func(i, j int) bool {
			return compareVersions(versions[i], versions[j]) < 0
		})

		for _, version := range versions {
			versionPath := filepath.Join(servicePath, version)
			serviceFile := filepath.Join(versionPath, "service.json")
			pluginsFile := filepath.Join(versionPath, "plugins.json")

			// Skip if service.json does not exist (e.g., non-version dirs).
			if _, err := os.Stat(serviceFile); os.IsNotExist(err) {
				continue
			}

			svc, err := ParseServiceFile(serviceFile, serviceName, version, ws.Name)
			if err != nil {
				log.Error().Err(err).
					Str("workspace", ws.Name).
					Str("service", serviceName).
					Str("version", version).
					Msg("failed to parse service.json, skipping")
				continue
			}

			plugins, err := ParsePluginsFile(pluginsFile)
			if err != nil {
				log.Warn().Err(err).
					Str("workspace", ws.Name).
					Str("service", serviceName).
					Str("version", version).
					Msg("failed to parse plugins.json, using defaults")
			}
			svc.Plugins = plugins

			// Check for duplicate gateway paths within this workspace.
			for _, route := range svc.Routes {
				key := route.Method + " " + route.GatewayPath
				if existing, ok := seen[key]; ok {
					log.Warn().
						Str("workspace", ws.Name).
						Str("route", key).
						Str("existing", existing).
						Str("new", serviceName+"/"+version).
						Msg("duplicate gateway path detected; new definition takes precedence")
				}
				seen[key] = serviceName + "/" + version
			}

			// Store the host mapping scoped to workspace to avoid cross-workspace collisions.
			cfg.HostMap[ws.Name+":"+serviceName] = svc.Host
			cfg.Routes = append(cfg.Routes, svc.Routes...)
			cfg.Services = append(cfg.Services, *svc)
		}
	}

	log.Debug().
		Str("workspace", ws.Name).
		Str("prefix", ws.Prefix).
		Int("services", countWorkspaceItems(cfg.Services, ws.Name)).
		Int("routes", countWorkspaceRoutes(cfg.Routes, ws.Name)).
		Msg("workspace loaded")

	return nil
}

// countWorkspaceItems returns how many services belong to the given workspace.
func countWorkspaceItems(services []ServiceConfig, workspace string) int {
	count := 0
	for _, s := range services {
		if s.Workspace == workspace {
			count++
		}
	}
	return count
}

// countWorkspaceRoutes returns how many routes belong to the given workspace.
func countWorkspaceRoutes(routes []Route, workspace string) int {
	count := 0
	for _, r := range routes {
		if r.Workspace == workspace {
			count++
		}
	}
	return count
}

// compareVersions compares two version strings (e.g., "v1", "v1.1", "v2.1") for sorting.
// It splits on "." and compares segment by segment, stripping leading "v".
func compareVersions(a, b string) int {
	partsA := splitVersion(a)
	partsB := splitVersion(b)

	maxLen := len(partsA)
	if len(partsB) > maxLen {
		maxLen = len(partsB)
	}

	for i := 0; i < maxLen; i++ {
		var pa, pb int
		if i < len(partsA) {
			pa = partsA[i]
		}
		if i < len(partsB) {
			pb = partsB[i]
		}
		if pa != pb {
			if pa < pb {
				return -1
			}
			return 1
		}
	}
	return 0
}

// splitVersion converts a version string like "v2.1" into [2, 1].
func splitVersion(v string) []int {
	v = strings.TrimPrefix(strings.ToLower(v), "v")
	parts := strings.Split(v, ".")
	result := make([]int, 0, len(parts))
	for _, p := range parts {
		n := 0
		for _, ch := range p {
			if ch >= '0' && ch <= '9' {
				n = n*10 + int(ch-'0')
			}
		}
		result = append(result, n)
	}
	return result
}
