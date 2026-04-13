package override_test

import (
	"testing"

	"krakend-local-proxy/internal/override"
)

func TestNew_Valid(t *testing.T) {
	m, err := override.New([]string{
		"billing-apis=http://localhost:5001",
		"auth-apis=https://localhost:5002",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !m.Has("", "billing-apis") {
		t.Error("expected billing-apis global override to be registered")
	}
	if !m.Has("", "auth-apis") {
		t.Error("expected auth-apis global override to be registered")
	}
}

func TestNew_ScopedOverride(t *testing.T) {
	m, err := override.New([]string{
		"fms:billing-apis=http://localhost:5001",
		"data-platform:analytics-api=http://localhost:5002",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Scoped override found for correct workspace.
	if !m.Has("fms", "billing-apis") {
		t.Error("expected fms:billing-apis scoped override to be registered")
	}
	if !m.Has("data-platform", "analytics-api") {
		t.Error("expected data-platform:analytics-api scoped override to be registered")
	}
	// Scoped override NOT found for wrong workspace.
	if m.Has("data-platform", "billing-apis") {
		t.Error("fms:billing-apis should not match data-platform workspace")
	}
	// Scoped override NOT found as global (empty workspace).
	if m.Has("", "billing-apis") {
		t.Error("scoped override should not resolve as global")
	}
}

func TestNew_InvalidFormat(t *testing.T) {
	_, err := override.New([]string{"no-equals-sign"})
	if err == nil {
		t.Error("expected error for missing '='")
	}
}

func TestNew_InvalidURL(t *testing.T) {
	_, err := override.New([]string{"billing-apis=not-a-url"})
	if err == nil {
		t.Error("expected error for non-http URL")
	}
}

func TestNew_EmptyServiceName(t *testing.T) {
	_, err := override.New([]string{"=http://localhost:5001"})
	if err == nil {
		t.Error("expected error for empty service name")
	}
}

func TestNew_EmptyWorkspaceOrServiceInScoped(t *testing.T) {
	_, err := override.New([]string{":billing-apis=http://localhost:5001"})
	if err == nil {
		t.Error("expected error for empty workspace in scoped override")
	}

	_, err = override.New([]string{"fms:=http://localhost:5001"})
	if err == nil {
		t.Error("expected error for empty service name in scoped override")
	}
}

func TestResolve_GlobalOverride(t *testing.T) {
	m, _ := override.New([]string{"billing-apis=http://localhost:5001"})
	// Global override resolves regardless of workspace.
	got := m.Resolve("fms", "billing-apis", "https://dev-billing-api.app.fintech.com")
	if got != "http://localhost:5001" {
		t.Errorf("Resolve = %q, want %q", got, "http://localhost:5001")
	}
	// Also resolves for a different workspace.
	got = m.Resolve("data-platform", "billing-apis", "https://dev-billing-api.app.fintech.com")
	if got != "http://localhost:5001" {
		t.Errorf("global Resolve with different workspace = %q, want %q", got, "http://localhost:5001")
	}
}

func TestResolve_ScopedOverrideTakesPrecedence(t *testing.T) {
	m, _ := override.New([]string{
		"billing-apis=http://localhost:5001",           // global
		"fms:billing-apis=http://localhost:5099",       // scoped — should win for fms
	})
	got := m.Resolve("fms", "billing-apis", "https://dev-billing-api.app.fintech.com")
	if got != "http://localhost:5099" {
		t.Errorf("scoped Resolve = %q, want %q", got, "http://localhost:5099")
	}
	// For a different workspace, global wins.
	got = m.Resolve("data-platform", "billing-apis", "https://dev-billing-api.app.fintech.com")
	if got != "http://localhost:5001" {
		t.Errorf("global fallback Resolve = %q, want %q", got, "http://localhost:5001")
	}
}

func TestResolve_WithoutOverride(t *testing.T) {
	m, _ := override.New([]string{"billing-apis=http://localhost:5001"})
	original := "https://dev-auth-api.fintech.net"
	got := m.Resolve("fms", "auth-apis", original)
	if got != original {
		t.Errorf("Resolve = %q, want original %q", got, original)
	}
}

func TestResolve_NilMap(t *testing.T) {
	var m *override.Map
	original := "https://dev-billing-api.app.fintech.com"
	got := m.Resolve("fms", "billing-apis", original)
	if got != original {
		t.Errorf("nil map Resolve = %q, want original %q", got, original)
	}
}

func TestResolve_TrailingSlashStripped(t *testing.T) {
	m, _ := override.New([]string{"billing-apis=http://localhost:5001/"})
	got := m.Resolve("fms", "billing-apis", "https://dev-billing-api.app.fintech.com")
	if got != "http://localhost:5001" {
		t.Errorf("Resolve = %q, expected trailing slash stripped", got)
	}
}

func TestAll_GlobalAndScoped(t *testing.T) {
	m, _ := override.New([]string{
		"billing-apis=http://localhost:5001",
		"fms:auth-apis=http://localhost:5002",
	})
	all := m.All()
	if len(all) != 2 {
		t.Errorf("All() len = %d, want 2", len(all))
	}
	if all["billing-apis"] != "http://localhost:5001" {
		t.Errorf("global key missing or wrong in All()")
	}
	if all["fms:auth-apis"] != "http://localhost:5002" {
		t.Errorf("scoped key missing or wrong in All()")
	}
}
