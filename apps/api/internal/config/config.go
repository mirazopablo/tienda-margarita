package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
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
	FCMProjectID     string
	FCMClientEmail   string
	FCMPrivateKey    string
	StorefrontURL    string
	DefaultLogoURL   string
	ThemePrimary     string
	ThemeSecondary   string
	ThemeAccent      string
	ThemeBackground  string
	AccessTokenTTL   time.Duration
	RefreshTokenTTL  time.Duration
}

// Load reads environment variables and validates required settings.
func Load() (Config, error) {
	accessMinutes := getEnvIntOrDefault("ACCESS_TOKEN_TTL_MINUTES", 60)
	refreshDays := getEnvIntOrDefault("REFRESH_TOKEN_TTL_DAYS", 60)

	cfg := Config{
		Port:             getEnvOrDefault("PORT", "8080"),
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		JWTSecret:        os.Getenv("JWT_SECRET"),
		UploadDir:        getEnvOrDefault("UPLOAD_DIR", "./uploads"),
		CORSOrigin:       getEnvOrDefault("CORS_ORIGIN", "http://localhost:3000"),
		CookieSecure:     strings.EqualFold(os.Getenv("COOKIE_SECURE"), "true"),
		TelegramBotToken: os.Getenv("TELEGRAM_BOT_TOKEN"),
		TelegramChatID:   os.Getenv("TELEGRAM_CHAT_ID"),
		FCMProjectID:     strings.TrimSpace(os.Getenv("FCM_PROJECT_ID")),
		FCMClientEmail:   strings.TrimSpace(os.Getenv("FCM_CLIENT_EMAIL")),
		FCMPrivateKey:    strings.ReplaceAll(strings.TrimSpace(os.Getenv("FCM_PRIVATE_KEY")), `\n`, "\n"),
		StorefrontURL:    strings.TrimRight(strings.TrimSpace(os.Getenv("STOREFRONT_URL")), "/"),
		DefaultLogoURL:   strings.TrimSpace(os.Getenv("DEFAULT_LOGO_URL")),
		ThemePrimary:     strings.TrimSpace(os.Getenv("THEME_PRIMARY")),
		ThemeSecondary:   strings.TrimSpace(os.Getenv("THEME_SECONDARY")),
		ThemeAccent:      strings.TrimSpace(os.Getenv("THEME_ACCENT")),
		ThemeBackground:  strings.TrimSpace(os.Getenv("THEME_BACKGROUND")),
		AccessTokenTTL:   time.Duration(accessMinutes) * time.Minute,
		RefreshTokenTTL:  time.Duration(refreshDays) * 24 * time.Hour,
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

func getEnvIntOrDefault(key string, fallback int) int {
	val := strings.TrimSpace(os.Getenv(key))
	if val == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(val)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}
