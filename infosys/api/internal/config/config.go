package config

import (
	"os"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	AppName                string
	AppEnv                 string
	DatabaseURL            string
	SupabaseURL            string
	SupabaseAnonKey        string
	SupabaseServiceRoleKey string
	SupabaseJWTSecret      string
	OpenWeatherMapAPIKey   string
	OpenWeatherMapBaseURL  string
	TomorrowIOAPIKey       string
	TomorrowIOBaseURL      string
	MQTTBrokerURL          string
	MQTTTopicPrefix        string
	MLServiceURL           string
	MLServiceToken         string
	CORSOrigins            string
	Port                   string
	MLArtifactDir          string
	RedisURL               string

	// AI & Voice Provider Config (kept strictly server-side)
	SarvamAPIKey         string
	SarvamBaseURL        string
	SarvamModel          string
	OllamaBaseURL        string
	OllamaPrimaryModel   string
	OllamaSecondaryModel string
	GeminiAPIKey         string
	GeminiLiveModel      string
	OpenAIAPIKey         string
	OpenAIRealtimeModel  string
}

func Load() *Config {
	_ = godotenv.Load()
	_ = godotenv.Load(".env")
	_ = godotenv.Load("infosys/api/.env")
	_ = godotenv.Load("api/.env")
	_ = godotenv.Load("../backend/.env")
	_ = godotenv.Load("../.env")

	return &Config{
		AppName:                env("APP_NAME", "Verdant"),
		AppEnv:                 env("APP_ENV", "development"),
		DatabaseURL:            env("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/irrigation"),
		SupabaseURL:            env("SUPABASE_URL", ""),
		SupabaseAnonKey:        env("SUPABASE_ANON_KEY", ""),
		SupabaseServiceRoleKey: env("SUPABASE_SERVICE_ROLE_KEY", ""),
		SupabaseJWTSecret:      env("SUPABASE_JWT_SECRET", ""),
		OpenWeatherMapAPIKey:   env("OPENWEATHERMAP_API_KEY", ""),
		OpenWeatherMapBaseURL:  env("OPENWEATHERMAP_BASE_URL", "https://api.openweathermap.org/data/2.5"),
		TomorrowIOAPIKey:       env("TOMORROWIO_API_KEY", ""),
		TomorrowIOBaseURL:      env("TOMORROWIO_BASE_URL", "https://api.tomorrow.io/v4"),
		MQTTBrokerURL:          env("MQTT_BROKER_URL", ""),
		MQTTTopicPrefix:        env("MQTT_TOPIC_PREFIX", "verdant/farms"),
		MLServiceURL:           env("ML_SERVICE_URL", "http://127.0.0.1:8005"),
		MLServiceToken:         env("ML_SERVICE_TOKEN", ""),
		CORSOrigins:            env("CORS_ORIGINS", "http://localhost:3000,http://localhost:5173,http://localhost:5174,http://localhost:4173,http://127.0.0.1:5173,http://127.0.0.1:5174"),
		Port:                   env("PORT", "8004"),
		MLArtifactDir:          env("ML_ARTIFACT_DIR", "internal/ml/artifacts"),
		RedisURL:               env("REDIS_URL", ""),

		SarvamAPIKey:         env("SARVAM_API_KEY", ""),
		SarvamBaseURL:        env("SARVAM_BASE_URL", "https://api.sarvam.ai/v1"),
		SarvamModel:          env("SARVAM_MODEL", "sarvam-m"),
		OllamaBaseURL:        env("OLLAMA_BASE_URL", "http://127.0.0.1:11434"),
		OllamaPrimaryModel:   env("OLLAMA_PRIMARY_MODEL", "llama3.2:latest"),
		OllamaSecondaryModel: env("OLLAMA_SECONDARY_MODEL", "mashriram/sarvam-1:latest"),
		GeminiAPIKey:         env("GEMINI_API_KEY", ""),
		GeminiLiveModel:      env("GEMINI_LIVE_MODEL", "models/gemini-2.0-flash-live-001"),
		OpenAIAPIKey:         env("OPENAI_API_KEY", ""),
		OpenAIRealtimeModel:  env("OPENAI_REALTIME_MODEL", "gpt-4o-realtime-preview"),
	}
}

// CORSOriginList parses comma-separated CORS origins; "*" or empty allows any origin.
func (c *Config) CORSOriginList() []string {
	value := strings.TrimSpace(c.CORSOrigins)
	if value == "" || value == "*" {
		return []string{"*"}
	}
	parts := strings.Split(value, ",")
	origins := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			origins = append(origins, trimmed)
		}
	}
	if len(origins) == 0 {
		return []string{"*"}
	}
	return origins
}

// ValidateStartup enforces fail-closed security constraints outside local development.
func (c *Config) ValidateStartup() string {
	envMode := strings.ToLower(strings.TrimSpace(c.AppEnv))
	if envMode == "production" || envMode == "prod" {
		if strings.TrimSpace(c.SupabaseURL) == "" {
			return "SUPABASE_URL must be configured in production"
		}
		if strings.TrimSpace(c.SupabaseJWTSecret) == "" && strings.TrimSpace(c.SupabaseServiceRoleKey) == "" {
			return "SUPABASE_JWT_SECRET or service key must be configured in production"
		}
		if strings.TrimSpace(c.CORSOrigins) == "*" {
			return "CORS_ORIGINS wildcard '*' is forbidden in production"
		}
	}
	return ""
}

func env(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}
