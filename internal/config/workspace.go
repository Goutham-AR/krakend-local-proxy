package config

import (
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// rawWorkspacesFile is the top-level structure of a workspaces.yaml file.
type rawWorkspacesFile struct {
	Workspaces []WorkspaceConfig `yaml:"workspaces"`
}

// LoadWorkspacesFile parses a workspaces YAML file and returns the list of workspaces.
//
// Example workspaces.yaml:
//
//	workspaces:
//	  - name: fms
//	    prefix: /fms
//	    services_dir: ../fms/services
//	  - name: data-platform
//	    prefix: /data-platform
//	    services_dir: ../data-platform/services
func LoadWorkspacesFile(path string) ([]WorkspaceConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading workspaces file %q: %w", path, err)
	}

	var raw rawWorkspacesFile
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parsing workspaces file %q: %w", path, err)
	}

	if err := validateWorkspaces(raw.Workspaces); err != nil {
		return nil, fmt.Errorf("invalid workspaces configuration: %w", err)
	}

	return raw.Workspaces, nil
}

// SingleWorkspace returns a single-workspace slice built from the legacy
// --config and --prefix CLI flags. This is the backward-compatibility path
// for users who do not use a workspaces.yaml file.
func SingleWorkspace(servicesDir, prefix string) []WorkspaceConfig {
	// Derive a workspace name from the prefix (e.g., "/fms" → "fms").
	name := strings.TrimPrefix(strings.TrimSpace(prefix), "/")
	if name == "" {
		name = "default"
	}
	return []WorkspaceConfig{
		{Name: name, Prefix: prefix, ServicesDir: servicesDir},
	}
}

// validateWorkspaces checks that workspace declarations are internally consistent.
func validateWorkspaces(workspaces []WorkspaceConfig) error {
	if len(workspaces) == 0 {
		return fmt.Errorf("no workspaces defined")
	}

	names := make(map[string]bool, len(workspaces))
	prefixes := make(map[string]bool, len(workspaces))

	for i, ws := range workspaces {
		if ws.Name == "" {
			return fmt.Errorf("workspace[%d]: name is required", i)
		}
		if ws.Prefix == "" {
			return fmt.Errorf("workspace %q: prefix is required", ws.Name)
		}
		if ws.ServicesDir == "" {
			return fmt.Errorf("workspace %q: services_dir is required", ws.Name)
		}
		if !strings.HasPrefix(ws.Prefix, "/") {
			return fmt.Errorf("workspace %q: prefix must start with / (got %q)", ws.Name, ws.Prefix)
		}
		if names[ws.Name] {
			return fmt.Errorf("duplicate workspace name %q", ws.Name)
		}
		if prefixes[ws.Prefix] {
			return fmt.Errorf("duplicate workspace prefix %q (workspace: %q)", ws.Prefix, ws.Name)
		}
		names[ws.Name] = true
		prefixes[ws.Prefix] = true
	}

	return nil
}
