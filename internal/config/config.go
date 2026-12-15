// Package config loads application settings from environment variables.
package config

import (
	"errors"
	"os"
	"strconv"
)

type Config struct {
	Port        string
	DatabaseURL string
	// SimpleProtocol disables prepared statements. Required when connecting
	// through Supabase's transaction pooler (port 6543).
	SimpleProtocol bool
	// SupabaseURL (https://<ref>.supabase.co) enables verifying tokens with
	// the project's signing keys. JWTSecret enables HS256 verification
	// instead: the legacy Supabase secret, or any local secret for
	// development. Exactly one of the two must be set.
	SupabaseURL string
	JWTSecret   string
}

func Load() (Config, error) {
	cfg := Config{
		Port:        getEnv("PORT", "8080"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		SupabaseURL: os.Getenv("SUPABASE_URL"),
		JWTSecret:   os.Getenv("SUPABASE_JWT_SECRET"),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	if (cfg.SupabaseURL == "") == (cfg.JWTSecret == "") {
		return Config{}, errors.New("set exactly one of SUPABASE_URL or SUPABASE_JWT_SECRET")
	}

	simple, err := strconv.ParseBool(getEnv("DB_SIMPLE_PROTOCOL", "false"))
	if err != nil {
		return Config{}, errors.New("DB_SIMPLE_PROTOCOL must be true or false")
	}
	cfg.SimpleProtocol = simple

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
