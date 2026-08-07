package config

import (
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	AppPort string
	AppEnv  string

	DBHost            string
	DBPort            string
	DBUser            string
	DBPassword        string
	DBName            string
	DBMaxOpenConns    int
	DBMaxIdleConns    int
	DBConnMaxLifetime time.Duration

	JWTAccessSecret  string
	JWTAccessExpiry  time.Duration
	JWTRefreshExpiry time.Duration

	AllowedOrigins []string

	LoginRateLimitMax    int
	LoginRateLimitWindow time.Duration
}

var Cfg *Config

// Load reads .env (if present) and populates the global Cfg.
// Missing .env is not fatal — in production, real environment
// variables are expected to be injected by the host/orchestrator.
func Load() *Config {
	if err := godotenv.Load(); err != nil {
		log.Println("no .env file found, relying on real environment variables")
	}

	cfg := &Config{
		AppPort: getEnv("APP_PORT", "3000"),
		AppEnv:  getEnv("APP_ENV", "development"),

		DBHost:     mustGetEnv("DB_HOST"),
		DBPort:     getEnv("DB_PORT", "1433"),
		DBUser:     mustGetEnv("DB_USER"),
		DBPassword: mustGetEnv("DB_PASSWORD"),
		DBName:     mustGetEnv("DB_NAME"),

		DBMaxOpenConns:    getEnvInt("DB_MAX_OPEN_CONNS", 25),
		DBMaxIdleConns:    getEnvInt("DB_MAX_IDLE_CONNS", 10),
		DBConnMaxLifetime: time.Duration(getEnvInt("DB_CONN_MAX_LIFETIME_MIN", 30)) * time.Minute,

		JWTAccessSecret:  mustGetEnv("JWT_ACCESS_SECRET"),
		JWTAccessExpiry:  time.Duration(getEnvInt("JWT_ACCESS_EXPIRY_MIN", 60)) * time.Minute,
		JWTRefreshExpiry: time.Duration(getEnvInt("JWT_REFRESH_EXPIRY_DAYS", 7)) * 24 * time.Hour,

		AllowedOrigins: strings.Split(getEnv("ALLOWED_ORIGINS", "http://localhost:5173"), ","),

		LoginRateLimitMax:    getEnvInt("LOGIN_RATE_LIMIT_MAX", 5),
		LoginRateLimitWindow: time.Duration(getEnvInt("LOGIN_RATE_LIMIT_WINDOW_MIN", 1)) * time.Minute,
	}

	if len(cfg.JWTAccessSecret) < 32 {
		log.Fatal("JWT_ACCESS_SECRET must be at least 32 characters long")
	}

	Cfg = cfg
	return cfg
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func mustGetEnv(key string) string {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		log.Fatalf("required environment variable %s is not set", key)
	}
	return v
}

func getEnvInt(key string, fallback int) int {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback
	}
	i, err := strconv.Atoi(v)
	if err != nil {
		log.Fatalf("environment variable %s must be an integer", key)
	}
	return i
}
