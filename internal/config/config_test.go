package config

import (
	"strings"
	"testing"
)

func setBaseEnv(t *testing.T) {
	t.Helper()
	t.Setenv("LISTEN_ADDR", "")
	t.Setenv("MULTICA_READ_DATABASE_URL", "")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("CONTROL_DATABASE_URL", "")
	t.Setenv("APP_DATABASE_URL", "")
	t.Setenv("API_TOKEN", "")
	t.Setenv("DASHBOARD_TOKEN", "")
	t.Setenv("ADMIN_ACCOUNTS", "")
	t.Setenv("DASHBOARD_ADMIN_EMAILS", "")
	t.Setenv("APP_ENV", "")
	t.Setenv("SESSION_TTL_HOURS", "")
	t.Setenv("DEMO_MODE", "")
	t.Setenv("DB_READONLY_SESSION", "")
	t.Setenv("SESSION_SECRET", "")
	t.Setenv("OIDC_ISSUER", "")
	t.Setenv("OIDC_CLIENT_ID", "")
	t.Setenv("OIDC_CLIENT_SECRET", "")
	t.Setenv("OIDC_REDIRECT_URI", "")
	t.Setenv("OIDC_ALLOWED_EMAILS", "")
	t.Setenv("MULTICA_API_URL", "")
}

func productionEnv(t *testing.T) {
	t.Helper()
	setBaseEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("MULTICA_READ_DATABASE_URL", "postgres://ro:ro@127.0.0.1:5432/multica?sslmode=disable")
	t.Setenv("CONTROL_DATABASE_URL", "postgres://control:control@127.0.0.1:5434/control?sslmode=disable")
	t.Setenv("ADMIN_ACCOUNTS", "admin:Str0ng-Password-For-Test")
	t.Setenv("SESSION_SECRET", strings.Repeat("s", 40))
}

func TestProductionRejectsPlaceholderAdminPassword(t *testing.T) {
	productionEnv(t)
	t.Setenv("ADMIN_ACCOUNTS", "admin:CHANGE_ME")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "CHANGE_ME") {
		t.Fatalf("Load() error = %v, want placeholder password rejection", err)
	}
}

func TestProductionAllowsRealAdminPassword(t *testing.T) {
	productionEnv(t)
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !cfg.Production() || len(cfg.AdminAccounts) != 1 || cfg.AdminAccounts[0].Password != "Str0ng-Password-For-Test" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

func TestProductionRejectsDemoMode(t *testing.T) {
	productionEnv(t)
	t.Setenv("DEMO_MODE", "1")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "DEMO_MODE") {
		t.Fatalf("Load() error = %v, want DEMO_MODE rejection", err)
	}
}

func TestProductionRejectsPlaceholderSessionSecret(t *testing.T) {
	productionEnv(t)
	t.Setenv("SESSION_SECRET", "CHANGE_ME")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "SESSION_SECRET") {
		t.Fatalf("Load() error = %v, want SESSION_SECRET rejection", err)
	}
}

func TestDevelopmentAllowsPlaceholderAdminForLocalDemo(t *testing.T) {
	setBaseEnv(t)
	t.Setenv("DEMO_MODE", "1")
	t.Setenv("ADMIN_ACCOUNTS", "admin:CHANGE_ME")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.AppEnv != "" || !cfg.DemoMode || len(cfg.AdminAccounts) != 1 {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}
