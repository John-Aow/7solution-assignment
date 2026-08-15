package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadUsesDefaultsAndConfiguredValues(t *testing.T) {
	t.Setenv("JWT_ACCESS_SECRET", "access-secret")
	t.Setenv("JWT_REFRESH_SECRET", "refresh-secret")
	for _, key := range []string{"HTTP_PORT", "MONGO_URI", "MONGO_DATABASE", "JWT_EXPIRATION", "JWT_REFRESH_EXPIRATION", "SHUTDOWN_TIMEOUT"} {
		t.Setenv(key, "")
	}
	t.Setenv("DEFAULT_ADMIN_EMAIL", "")
	t.Setenv("DEFAULT_ADMIN_PASSWORD", "")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.HTTPPort != "8080" || cfg.MongoDatabase != "user_management" || cfg.JWTExpiration != 24*time.Hour || cfg.JWTRefreshExpiration != 168*time.Hour {
		t.Fatalf("unexpected defaults: %#v", cfg)
	}

	t.Setenv("HTTP_PORT", "9090")
	t.Setenv("MONGO_URI", "mongodb://example:27017")
	t.Setenv("MONGO_DATABASE", "test_db")
	t.Setenv("JWT_EXPIRATION", "30m")
	t.Setenv("JWT_REFRESH_EXPIRATION", "48h")
	t.Setenv("SHUTDOWN_TIMEOUT", "5s")
	t.Setenv("DEFAULT_ADMIN_EMAIL", "admin@example.com")
	t.Setenv("DEFAULT_ADMIN_PASSWORD", "admin12345")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load() configured error = %v", err)
	}
	if cfg.HTTPPort != "9090" || cfg.MongoURI != "mongodb://example:27017" || cfg.MongoDatabase != "test_db" || cfg.JWTExpiration != 30*time.Minute || cfg.JWTRefreshExpiration != 48*time.Hour || cfg.ShutdownTimeout != 5*time.Second || cfg.DefaultAdminEmail != "admin@example.com" || cfg.DefaultAdminPassword != "admin12345" {
		t.Fatalf("unexpected configured values: %#v", cfg)
	}
}

func TestLoadRejectsInvalidConfiguration(t *testing.T) {
	tests := []struct {
		name string
		set  func(*testing.T)
		want string
	}{
		{name: "missing access secret", set: func(t *testing.T) { t.Setenv("JWT_ACCESS_SECRET", "") }, want: "JWT_ACCESS_SECRET is required"},
		{name: "missing refresh secret", set: func(t *testing.T) { t.Setenv("JWT_ACCESS_SECRET", "access"); t.Setenv("JWT_REFRESH_SECRET", "") }, want: "JWT_REFRESH_SECRET is required"},
		{name: "same secrets", set: func(t *testing.T) { t.Setenv("JWT_ACCESS_SECRET", "same"); t.Setenv("JWT_REFRESH_SECRET", "same") }, want: "must be different"},
		{name: "invalid access duration", set: func(t *testing.T) {
			t.Setenv("JWT_ACCESS_SECRET", "access")
			t.Setenv("JWT_REFRESH_SECRET", "refresh")
			t.Setenv("JWT_EXPIRATION", "invalid")
		}, want: "JWT_EXPIRATION must be positive"},
		{name: "refresh not longer", set: func(t *testing.T) {
			t.Setenv("JWT_ACCESS_SECRET", "access")
			t.Setenv("JWT_REFRESH_SECRET", "refresh")
			t.Setenv("JWT_EXPIRATION", "2h")
			t.Setenv("JWT_REFRESH_EXPIRATION", "1h")
		}, want: "JWT_REFRESH_EXPIRATION must be greater"},
		{name: "partial default admin configuration", set: func(t *testing.T) {
			t.Setenv("JWT_ACCESS_SECRET", "access")
			t.Setenv("JWT_REFRESH_SECRET", "refresh")
			t.Setenv("DEFAULT_ADMIN_EMAIL", "admin@example.com")
		}, want: "DEFAULT_ADMIN_EMAIL and DEFAULT_ADMIN_PASSWORD must be set together"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			for _, key := range []string{"JWT_ACCESS_SECRET", "JWT_REFRESH_SECRET", "JWT_EXPIRATION", "JWT_REFRESH_EXPIRATION", "DEFAULT_ADMIN_EMAIL", "DEFAULT_ADMIN_PASSWORD"} {
				t.Setenv(key, "")
			}
			test.set(t)
			_, err := Load()
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Load() error = %v, want %q", err, test.want)
			}
		})
	}
}
