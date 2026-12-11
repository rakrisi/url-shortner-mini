package config

import (
	"os"
	"strings"
)

type Config struct {
	Port          string
	DBPath        string
	AdminPassword string
	SessionSecret string
	BaseURL       string
}

func Load() Config {
	port := env("PORT", "8080")

	return Config{
		Port:          port,
		DBPath:        env("DB_PATH", "./data/links.db"),
		AdminPassword: env("ADMIN_PASSWORD", "admin"),
		SessionSecret: env("SESSION_SECRET", ""),
		BaseURL:       strings.TrimRight(env("BASE_URL", "http://localhost:"+port), "/"),
	}
}

func (c Config) Addr() string {
	return ":" + c.Port
}

func (c Config) UsesDefaultPassword() bool {
	return c.AdminPassword == "admin"
}

func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
