package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"krakend-local-proxy/internal/config"
)

func TestLoadWorkspacesFile_Valid(t *testing.T) {
	dir := t.TempDir()
	yaml := `
workspaces:
  - name: fms
    prefix: /fms
    services_dir: ../fms/services
  - name: data-platform
    prefix: /data-platform
    services_dir: ../data-platform/services
`
	if err := os.WriteFile(filepath.Join(dir, "workspaces.yaml"), []byte(yaml), 0644); err != nil {
		t.Fatal(err)
	}

	workspaces, err := config.LoadWorkspacesFile(filepath.Join(dir, "workspaces.yaml"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(workspaces) != 2 {
		t.Fatalf("workspaces count = %d, want 2", len(workspaces))
	}
	if workspaces[0].Name != "fms" || workspaces[0].Prefix != "/fms" {
		t.Errorf("workspace[0] = %+v, want name=fms prefix=/fms", workspaces[0])
	}
	if workspaces[1].Name != "data-platform" || workspaces[1].Prefix != "/data-platform" {
		t.Errorf("workspace[1] = %+v, want name=data-platform prefix=/data-platform", workspaces[1])
	}
}

func TestLoadWorkspacesFile_NotFound(t *testing.T) {
	_, err := config.LoadWorkspacesFile("/nonexistent/workspaces.yaml")
	if err == nil {
		t.Error("expected error for missing file")
	}
}

func TestLoadWorkspacesFile_InvalidYAML(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "workspaces.yaml"), []byte(":::not yaml:::"), 0644); err != nil {
		t.Fatal(err)
	}
	_, err := config.LoadWorkspacesFile(filepath.Join(dir, "workspaces.yaml"))
	if err == nil {
		t.Error("expected error for invalid YAML")
	}
}

func TestLoadWorkspacesFile_Empty(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "workspaces.yaml"), []byte("workspaces: []"), 0644); err != nil {
		t.Fatal(err)
	}
	_, err := config.LoadWorkspacesFile(filepath.Join(dir, "workspaces.yaml"))
	if err == nil {
		t.Error("expected error for empty workspaces list")
	}
}

func TestLoadWorkspacesFile_DuplicateName(t *testing.T) {
	dir := t.TempDir()
	yaml := `
workspaces:
  - name: fms
    prefix: /fms
    services_dir: ./a
  - name: fms
    prefix: /fms2
    services_dir: ./b
`
	if err := os.WriteFile(filepath.Join(dir, "workspaces.yaml"), []byte(yaml), 0644); err != nil {
		t.Fatal(err)
	}
	_, err := config.LoadWorkspacesFile(filepath.Join(dir, "workspaces.yaml"))
	if err == nil {
		t.Error("expected error for duplicate workspace name")
	}
}

func TestLoadWorkspacesFile_DuplicatePrefix(t *testing.T) {
	dir := t.TempDir()
	yaml := `
workspaces:
  - name: fms
    prefix: /fms
    services_dir: ./a
  - name: other
    prefix: /fms
    services_dir: ./b
`
	if err := os.WriteFile(filepath.Join(dir, "workspaces.yaml"), []byte(yaml), 0644); err != nil {
		t.Fatal(err)
	}
	_, err := config.LoadWorkspacesFile(filepath.Join(dir, "workspaces.yaml"))
	if err == nil {
		t.Error("expected error for duplicate workspace prefix")
	}
}

func TestLoadWorkspacesFile_MissingPrefix(t *testing.T) {
	dir := t.TempDir()
	yaml := `
workspaces:
  - name: fms
    services_dir: ./services
`
	if err := os.WriteFile(filepath.Join(dir, "workspaces.yaml"), []byte(yaml), 0644); err != nil {
		t.Fatal(err)
	}
	_, err := config.LoadWorkspacesFile(filepath.Join(dir, "workspaces.yaml"))
	if err == nil {
		t.Error("expected error for missing prefix")
	}
}

func TestLoadWorkspacesFile_PrefixMustStartWithSlash(t *testing.T) {
	dir := t.TempDir()
	yaml := `
workspaces:
  - name: fms
    prefix: fms
    services_dir: ./services
`
	if err := os.WriteFile(filepath.Join(dir, "workspaces.yaml"), []byte(yaml), 0644); err != nil {
		t.Fatal(err)
	}
	_, err := config.LoadWorkspacesFile(filepath.Join(dir, "workspaces.yaml"))
	if err == nil {
		t.Error("expected error for prefix not starting with /")
	}
}

func TestSingleWorkspace(t *testing.T) {
	wss := config.SingleWorkspace("./services", "/fms")
	if len(wss) != 1 {
		t.Fatalf("len = %d, want 1", len(wss))
	}
	ws := wss[0]
	if ws.Name != "fms" {
		t.Errorf("name = %q, want fms", ws.Name)
	}
	if ws.Prefix != "/fms" {
		t.Errorf("prefix = %q, want /fms", ws.Prefix)
	}
	if ws.ServicesDir != "./services" {
		t.Errorf("services_dir = %q, want ./services", ws.ServicesDir)
	}
}

func TestSingleWorkspace_EmptyPrefix(t *testing.T) {
	wss := config.SingleWorkspace("./services", "/")
	if wss[0].Name != "default" {
		t.Errorf("name = %q, want default for root prefix", wss[0].Name)
	}
}
