package config

import "testing"

func TestLoadDefaultsAndOverrides(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://example/test")
	t.Setenv("PORT", "9090")
	t.Setenv("SESSION_SECURE", "true")
	t.Setenv("MAX_UPLOAD_MB", "5")
	t.Setenv("MAX_IMPORT_MB", "3")
	t.Setenv("SUPABASE_URL", "https://project.supabase.co")
	t.Setenv("SUPABASE_SERVICE_ROLE_KEY", "server-only-key")
	t.Setenv("SUPABASE_STORAGE_BUCKET", "church-media")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Addr != ":9090" || cfg.WebDir != "web" || cfg.AdminDir != "admin" || cfg.UploadDir != "data/uploads" {
		t.Fatalf("unexpected config defaults: %+v", cfg)
	}
	if !cfg.SessionSecure || cfg.MaxUploadBytes != 5*1024*1024 || cfg.MaxImportBytes != 3*1024*1024 {
		t.Fatalf("unexpected overrides: %+v", cfg)
	}
	if cfg.SupabaseURL != "https://project.supabase.co" || cfg.SupabaseServiceRoleKey != "server-only-key" || cfg.SupabaseStorageBucket != "church-media" {
		t.Fatalf("unexpected Supabase config: %+v", cfg)
	}
}

func TestLoadRequiresDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	if _, err := Load(); err == nil {
		t.Fatal("expected missing DATABASE_URL to error")
	}
}

func TestLoadRejectsInvalidLimits(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://example/test")
	t.Setenv("MAX_UPLOAD_MB", "zero")
	if _, err := Load(); err == nil {
		t.Fatal("expected invalid MAX_UPLOAD_MB to error")
	}
}
