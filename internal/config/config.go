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
}

func Load() (Config, error) {
	cfg := Config{
		Port:        getEnv("PORT", "8080"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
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
