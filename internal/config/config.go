package config

import (
	"fmt"
	"os"
	"time"
)

type Config struct {
	HTTPPort             string
	MongoURI             string
	MongoDatabase        string
	JWTAccessSecret      string
	JWTRefreshSecret     string
	JWTExpiration        time.Duration
	JWTRefreshExpiration time.Duration
	ShutdownTimeout      time.Duration
	DefaultAdminEmail    string
	DefaultAdminPassword string
}

func Load() (Config, error) {
	cfg := Config{
		HTTPPort:             value("HTTP_PORT", "8080"),
		MongoURI:             value("MONGO_URI", "mongodb://localhost:27017"),
		MongoDatabase:        value("MONGO_DATABASE", "user_management"),
		JWTAccessSecret:      os.Getenv("JWT_ACCESS_SECRET"),
		JWTRefreshSecret:     os.Getenv("JWT_REFRESH_SECRET"),
		JWTExpiration:        duration("JWT_EXPIRATION", "24h"),
		JWTRefreshExpiration: duration("JWT_REFRESH_EXPIRATION", "168h"),
		ShutdownTimeout:      duration("SHUTDOWN_TIMEOUT", "10s"),
		DefaultAdminEmail:    os.Getenv("DEFAULT_ADMIN_EMAIL"),
		DefaultAdminPassword: os.Getenv("DEFAULT_ADMIN_PASSWORD"),
	}
	if cfg.JWTAccessSecret == "" {
		return Config{}, fmt.Errorf("JWT_ACCESS_SECRET is required")
	}
	if cfg.JWTRefreshSecret == "" {
		return Config{}, fmt.Errorf("JWT_REFRESH_SECRET is required")
	}
	if cfg.JWTAccessSecret == cfg.JWTRefreshSecret {
		return Config{}, fmt.Errorf("JWT_ACCESS_SECRET and JWT_REFRESH_SECRET must be different")
	}
	if cfg.JWTExpiration <= 0 {
		return Config{}, fmt.Errorf("JWT_EXPIRATION must be positive")
	}
	if cfg.JWTRefreshExpiration <= cfg.JWTExpiration {
		return Config{}, fmt.Errorf("JWT_REFRESH_EXPIRATION must be greater than JWT_EXPIRATION")
	}
	if (cfg.DefaultAdminEmail == "") != (cfg.DefaultAdminPassword == "") {
		return Config{}, fmt.Errorf("DEFAULT_ADMIN_EMAIL and DEFAULT_ADMIN_PASSWORD must be set together")
	}
	return cfg, nil
}

func value(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
func duration(key, fallback string) time.Duration {
	v, err := time.ParseDuration(value(key, fallback))
	if err != nil {
		return 0
	}
	return v
}
