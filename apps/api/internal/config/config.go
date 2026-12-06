package config

import (
	"fmt"
	"os"
	"strings"
)

// Config holds runtime configuration loaded from environment variables.
type Config struct {
	Port             string
	DatabaseURL      string
	JWTSecret        string
	UploadDir        string
	CORSOrigin       string
	CookieSecure     bool
	TelegramBotToken string
	TelegramChatID   string
}

// Load reads environment variables and validates required settings.
func Load() (Config, error) {
	cfg := Config{
		Port:             getEnvOrDefault("PORT", "8080"),
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		JWTSecret:        os.Getenv("JWT_SECRET"),
		UploadDir:        getEnvOrDefault("UPLOAD_DIR", "./uploads"),
		CORSOrigin:       getEnvOrDefault("CORS_ORIGIN", "http://localhost:3000"),
		CookieSecure:     strings.EqualFold(os.Getenv("COOKIE_SECURE"), "true"),
		TelegramBotToken: os.Getenv("TELEGRAM_BOT_TOKEN"),
		TelegramChatID:   os.Getenv("TELEGRAM_CHAT_ID"),
	}

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if cfg.JWTSecret == "" {
		return Config{}, fmt.Errorf("JWT_SECRET is required")
	}

	return cfg, nil
}

func getEnvOrDefault(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}
