package config

import (
	"os"
)

type Config struct {
	BotToken    string
	DatabaseURL string
	LogLevel    string
}

func LoadConfig() *Config {
	return &Config{
		BotToken:    getEnv("BOT_TOKEN", ""),
		DatabaseURL: getEnv("DATABASE_URL", "postgresql://localhost/tgbot?sslmode=disable"),
		LogLevel:    getEnv("LOG_LEVEL", "info"),
	}
}

func getEnv(key, defaultVal string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultVal
}
