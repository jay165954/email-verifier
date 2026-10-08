package config

import (
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/emailverifierpro/backend/pkg/storage"
)

// Config represents all application runtime configurations
type Config struct {
	Environment            string
	Port                   string
	DatabaseURL            string
	SupabaseURL            string
	SupabaseAnonKey        string
	SupabaseServiceRoleKey string
	AppURL                 string
	APIURL                 string
	CORSOrigins            []string
	JWTSecret              string
	RateLimitRPM           int
	RedisURL               string
	RedisPassword          string
	RedisQueueKey          string

	// S3 Storage Configuration
	S3Bucket          string
	S3Region          string
	S3AccessKeyID     string
	S3SecretAccessKey string
	S3SessionToken    string
	S3Endpoint        string
	S3UseSSL          bool
	S3ForcePathStyle  bool
}

// Load reads environment variables and sets defaults
func Load() *Config {
	region := getEnv("S3_REGION", getEnv("AWS_REGION", "ap-south-1"))
	accessKey := getEnv("S3_ACCESS_KEY_ID", getEnv("AWS_ACCESS_KEY_ID", ""))
	secretKey := getEnv("S3_SECRET_ACCESS_KEY", getEnv("AWS_SECRET_ACCESS_KEY", ""))
	sessionToken := getEnv("AWS_SESSION_TOKEN", getEnv("S3_SESSION_TOKEN", ""))

	jwtSecret := getEnv("SUPABASE_JWT_SECRET", getEnv("JWT_SECRET", "super-secret-jwt-key-minimum-32-chars-long"))

	return &Config{
		Environment:            getEnv("ENVIRONMENT", "development"),
		Port:                   getEnv("PORT", "8080"),
		DatabaseURL:            getEnv("DATABASE_URL", "postgresql://postgres:postgres@localhost:5432/verifier_db?sslmode=disable"),
		SupabaseURL:            getEnv("SUPABASE_URL", "https://example.supabase.co"),
		SupabaseAnonKey:        getEnv("SUPABASE_ANON_KEY", ""),
		SupabaseServiceRoleKey: getEnv("SUPABASE_SERVICE_ROLE_KEY", "example_service_role_key"),
		AppURL:                 getEnv("APP_URL", "https://example.com"),
		APIURL:                 getEnv("API_URL", "https://api.example.com"),
		CORSOrigins:            getEnvSlice("CORS_ORIGINS", []string{"https://example.com", "http://localhost:3000"}),
		JWTSecret:              jwtSecret,
		RateLimitRPM:           getEnvInt("RATE_LIMIT_RPM", 120),
		RedisURL:               getEnv("REDIS_URL", "redis://localhost:6379/0"),
		RedisPassword:          getEnv("REDIS_PASSWORD", ""),
		RedisQueueKey:          getEnv("REDIS_STREAM_KEY", "email_verifier:jobs:stream"),
		S3Bucket:               getEnv("S3_BUCKET", getEnv("AWS_S3_BUCKET", "email-verifier-pro-storage")),
		S3Region:               region,
		S3AccessKeyID:          accessKey,
		S3SecretAccessKey:      secretKey,
		S3SessionToken:         sessionToken,
		S3Endpoint:             getEnv("S3_ENDPOINT", ""),
		S3UseSSL:               getEnv("S3_USE_SSL", "true") != "false",
		S3ForcePathStyle:       getEnv("S3_FORCE_PATH_STYLE", "false") == "true",
	}
}

// StorageConfig maps Config settings to storage.S3Config for S3 client initialization
func (c *Config) StorageConfig() storage.S3Config {
	return storage.S3Config{
		Bucket:          c.S3Bucket,
		Region:          c.S3Region,
		AccessKeyID:     c.S3AccessKeyID,
		SecretAccessKey: c.S3SecretAccessKey,
		SessionToken:    c.S3SessionToken,
		Endpoint:        c.S3Endpoint,
		UseSSL:          c.S3UseSSL,
		ForcePathStyle:  c.S3ForcePathStyle,
		PresignedTTL:    15 * time.Minute,
	}
}

func getEnv(key, defaultVal string) string {
	if val, ok := os.LookupEnv(key); ok && val != "" {
		return val
	}
	return defaultVal
}

func getEnvSlice(key string, defaultVal []string) []string {
	if val, ok := os.LookupEnv(key); ok && val != "" {
		parts := strings.Split(val, ",")
		var cleaned []string
		for _, p := range parts {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				cleaned = append(cleaned, trimmed)
			}
		}
		if len(cleaned) > 0 {
			return cleaned
		}
	}
	return defaultVal
}

func getEnvInt(key string, defaultVal int) int {
	if val, ok := os.LookupEnv(key); ok && val != "" {
		if i, err := strconv.Atoi(val); err == nil {
			return i
		}
	}
	return defaultVal
}
