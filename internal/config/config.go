// Package config loads every setting from environment variables, with sane
// defaults for local development. There is deliberately no config file, no
// command-line flags and no hardcoded identifier: it follows the twelve-factor
// principle that config lives in the environment (Part 3 of the course).
package config

import (
	"os"
	"strconv"
	"time"

	"github.com/Linkify-Solutions-Inc/devops-tutorial-app/internal/version"
)

// Config is the resolved configuration for one process.
type Config struct {
	// ServiceName is the OpenTelemetry service.name and appears in traces and
	// metrics. The worker sets a distinct name so a distributed trace shows two
	// services.
	ServiceName string

	// Build metadata surfaced by GET /version (injected via ldflags).
	Version   string
	Commit    string
	BuildTime string
	Flavour   string

	HTTPAddr string

	DatabaseURL string

	RedisAddr     string
	RedisPassword string
	RedisDB       int

	// OTLPEndpoint is read from OTEL_EXPORTER_OTLP_ENDPOINT; empty means "don't
	// export, just drop spans" (Prometheus still scrapes /metrics).
	OTLPEndpoint string

	// ChaosEnabled gates the /chaos/* endpoints (Part 7 drills). Default false.
	ChaosEnabled bool
	// ChaosSlowStart is the marker file /chaos/slow-start writes and boot reads.
	ChaosSlowStart string

	// ShutdownDelay makes graceful shutdown deliberately slow, so Part 4 can
	// observe connection draining and PodDisruptionBudgets.
	ShutdownDelay time.Duration
	// ShutdownTimeout bounds the final http.Server.Shutdown drain.
	ShutdownTimeout time.Duration

	LogLevel string
}

// Load reads the environment and returns the resolved Config.
func Load() Config {
	return Config{
		ServiceName:     getenv("APP_NAME", "devops-app"),
		Version:         version.Version,
		Commit:          version.Commit,
		BuildTime:       version.BuildTime,
		Flavour:         getenv("APP_FLAVOUR", version.Flavour),
		HTTPAddr:        getenv("HTTP_ADDR", ":8080"),
		DatabaseURL:     getenv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/devops?sslmode=disable"),
		RedisAddr:       getenv("REDIS_ADDR", "localhost:6379"),
		RedisPassword:   getenv("REDIS_PASSWORD", ""),
		RedisDB:         getenvInt("REDIS_DB", 0),
		OTLPEndpoint:    getenv("OTEL_EXPORTER_OTLP_ENDPOINT", ""),
		ChaosEnabled:    getenvBool("CHAOS_ENABLED", false),
		ChaosSlowStart:  getenv("CHAOS_SLOW_START_FILE", "/tmp/chaos-slow-start"),
		ShutdownDelay:   getenvDuration("SHUTDOWN_DELAY", 0),
		ShutdownTimeout: getenvDuration("SHUTDOWN_GRACE_SECONDS", 30*time.Second),
		LogLevel:        getenv("LOG_LEVEL", "info"),
	}
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getenvInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func getenvBool(key string, def bool) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}

func getenvDuration(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return def
}
