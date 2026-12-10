// Package config loads all server configuration from environment variables.
package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	Port           string
	DatabaseURL    string
	RedisURL       string
	JWTSecret      string
	JWTExpiry      time.Duration
	DialIntervalMs int
	PublishDelay   time.Duration

	// Voice providers (OpenAI-compatible HTTP). Empty API key => mock provider.
	LLMBaseURL string
	LLMAPIKey  string
	LLMModel   string
	ASRBaseURL string
	ASRAPIKey  string
	TTSBaseURL string
	TTSAPIKey  string
	TTSVoice   string
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func Load() Config {
	return Config{
		Port:           env("PORT", "8080"),
		DatabaseURL:    env("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/aicc_replica?sslmode=disable"),
		RedisURL:       env("REDIS_URL", "redis://localhost:6379/0"),
		JWTSecret:      env("JWT_SECRET", "dev-secret-change-me"),
		JWTExpiry:      24 * time.Hour,
		DialIntervalMs: envInt("DIAL_INTERVAL_MS", 500),
		PublishDelay:   time.Duration(envInt("PUBLISH_DELAY_SEC", 3)) * time.Second,

		LLMBaseURL: env("LLM_BASE_URL", "https://api.openai.com/v1"),
		LLMAPIKey:  env("LLM_API_KEY", ""),
		LLMModel:   env("LLM_MODEL", "gpt-4o-mini"),
		ASRBaseURL: env("ASR_BASE_URL", "https://api.openai.com/v1"),
		ASRAPIKey:  env("ASR_API_KEY", ""),
		TTSBaseURL: env("TTS_BASE_URL", "https://api.openai.com/v1"),
		TTSAPIKey:  env("TTS_API_KEY", ""),
		TTSVoice:   env("TTS_VOICE", "alloy"),
	}
}
