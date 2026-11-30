package config

import "testing"

func TestProductionStartupSecurityGuard(t *testing.T) {
	devCfg := &Config{AppEnv: "development"}
	if msg := devCfg.ValidateStartup(); msg != "" {
		t.Fatalf("expected development config to pass, got %q", msg)
	}

	prodNoJWT := &Config{AppEnv: "production", SupabaseURL: "https://x.supabase.co", CORSOrigins: "https://verdant.farm"}
	if msg := prodNoJWT.ValidateStartup(); msg == "" {
		t.Fatalf("expected production without JWT secret to fail")
	}

	prodWildcard := &Config{AppEnv: "production", SupabaseURL: "https://x.supabase.co", SupabaseJWTSecret: "secret", CORSOrigins: "*"}
	if msg := prodWildcard.ValidateStartup(); msg == "" {
		t.Fatalf("expected production wildcard CORS to fail")
	}

	prodValid := &Config{AppEnv: "production", SupabaseURL: "https://x.supabase.co", SupabaseJWTSecret: "secret", CORSOrigins: "https://verdant.farm"}
	if msg := prodValid.ValidateStartup(); msg != "" {
		t.Fatalf("expected valid production config to pass, got %q", msg)
	}
}
