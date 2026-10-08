package config

import (
	"os"
	"testing"
)

func TestConfigSupabaseIntegration(t *testing.T) {
	cfg := Load()

	if cfg.SupabaseURL == "" {
		t.Errorf("expected SupabaseURL to have a valid configured or fallback value")
	}

	// Test environment variable overrides without logging secrets
	os.Setenv("SUPABASE_URL", "https://custom-project.supabase.co")
	os.Setenv("SUPABASE_ANON_KEY", "custom_anon_token")
	os.Setenv("SUPABASE_SERVICE_ROLE_KEY", "custom_service_role_token")
	os.Setenv("DATABASE_URL", "postgresql://user:pass@host:5432/db")

	updated := Load()

	if updated.SupabaseURL != "https://custom-project.supabase.co" {
		t.Errorf("failed to override SupabaseURL from environment")
	}
	if updated.SupabaseAnonKey != "custom_anon_token" {
		t.Errorf("failed to override SupabaseAnonKey from environment")
	}
	if updated.SupabaseServiceRoleKey != "custom_service_role_token" {
		t.Errorf("failed to override SupabaseServiceRoleKey from environment")
	}
	if updated.DatabaseURL != "postgresql://user:pass@host:5432/db" {
		t.Errorf("failed to override DatabaseURL from environment")
	}

	// Clean up test env overrides
	os.Unsetenv("SUPABASE_URL")
	os.Unsetenv("SUPABASE_ANON_KEY")
	os.Unsetenv("SUPABASE_SERVICE_ROLE_KEY")
	os.Unsetenv("DATABASE_URL")
}
