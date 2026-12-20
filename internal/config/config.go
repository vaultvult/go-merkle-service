package config

import (
	"os"
	"strconv"
)

type Config struct {
	Addr        string
	Workers     int
	Environment string
}

func Load() Config {
	return Config{
		Addr:        env("ADDR", ":8080"),
		Workers:     envInt("WORKERS", 4),
		Environment: env("APP_ENV", "development"),
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}
