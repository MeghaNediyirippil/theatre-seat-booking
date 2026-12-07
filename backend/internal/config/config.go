// Package config reads all runtime settings from environment variables.
// Every setting has a default that works with docker-compose.yml, so the app
// starts without any extra configuration.
package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	DatabaseURL   string
	Port          string
	AllowedOrigin string        // CORS origin for the frontend ("*" allows any)
	HoldDuration  time.Duration // how long seats stay held during checkout
	SeedData      bool          // insert demo theatres/shows on startup
	Timezone      string        // timezone used to place seeded show times
}

func Load() Config {
	return Config{
		DatabaseURL:   getEnv("DATABASE_URL", "postgres://theatre:theatre@localhost:5432/theatre?sslmode=disable"),
		Port:          getEnv("PORT", "8080"),
		AllowedOrigin: getEnv("ALLOWED_ORIGIN", "*"),
		HoldDuration:  time.Duration(getEnvInt("HOLD_DURATION_SECONDS", 300)) * time.Second,
		SeedData:      getEnv("SEED_DATA", "true") == "true",
		Timezone:      getEnv("APP_TIMEZONE", "Asia/Kolkata"),
	}
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v, err := strconv.Atoi(os.Getenv(key)); err == nil && v > 0 {
		return v
	}
	return fallback
}
