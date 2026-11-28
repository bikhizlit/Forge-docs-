package config

import (
	"os"
	"time"
)

type Config struct {
	HTTPAddr    string
	DatabaseURL string
	UploadDir   string
	BrowserBin  string
	WebOrigin   string
	AIAPIKey    string
	AIModel     string
	AIAPIURL    string
	AITimeout   time.Duration
}

func Load() Config {
	return Config{
		HTTPAddr:    value("HTTP_ADDR", ":8090"),
		DatabaseURL: value("DATABASE_URL", ""),
		UploadDir:   value("UPLOAD_DIR", "./uploads"),
		BrowserBin:  value("BROWSER_BIN", ""),
		WebOrigin:   value("WEB_ORIGIN", "http://localhost:5173"),
		AIAPIKey:    value("OPENAI_API_KEY", ""),
		AIModel:     value("AI_MODEL", "google/gemma-4-31b-it:free"),
		AIAPIURL:    value("AI_API_URL", "https://openrouter.ai/api/v1/responses"),
		AITimeout:   duration("AI_TIMEOUT", 150*time.Second),
	}
}

func value(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func duration(key string, fallback time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(v)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}
