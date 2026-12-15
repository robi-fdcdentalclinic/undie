package config

import (
	"os"
	"strconv"
	"strings"
)

// DefaultDevAuthSecret is used only when UNDIE_ENV is not production.
const DefaultDevAuthSecret = "undie-dev-auth-secret-change-in-production"

// Config holds runtime configuration for the server and compute engine.
type Config struct {
	Env              string
	DatabaseURL      string
	ReadDatabaseURL  string
	HTTPAddr         string
	CEWorkers        int
	AuthSecret       string
	DefaultAdminPass string
	CORSOrigins      []string
	StaticDir        string
	WebContext       string
	CacheEnabled     bool
	OTelEndpoint     string
	OTelLocalStdout  bool
}

// Load reads configuration from environment variables with safe development defaults.
func Load() Config {
	corsRaw := envOr("CORS_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173")
	var origins []string
	for _, o := range strings.Split(corsRaw, ",") {
		o = strings.TrimSpace(o)
		if o != "" {
			origins = append(origins, o)
		}
	}

	workers := 2
	if raw := os.Getenv("CE_WORKERS"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 && v <= 32 {
			workers = v
		}
	}

	cacheEnabled := !strings.EqualFold(strings.TrimSpace(os.Getenv("CACHE_ENABLED")), "false")
	otelLocal := strings.EqualFold(strings.TrimSpace(os.Getenv("OTEL_LOCAL_STDOUT")), "true")

	return Config{
		Env:              strings.ToLower(envOr("UNDIE_ENV", "development")),
		DatabaseURL:      envOr("DATABASE_URL", "postgres://undie:undie_dev_password@localhost:5433/undie?sslmode=disable"),
		ReadDatabaseURL:  strings.TrimSpace(os.Getenv("READ_DATABASE_URL")),
		HTTPAddr:         envOr("HTTP_ADDR", ":9000"),
		CEWorkers:        workers,
		AuthSecret:       envOr("AUTH_SECRET", DefaultDevAuthSecret),
		DefaultAdminPass: envOr("DEFAULT_ADMIN_PASSWORD", "admin"),
		CORSOrigins:      origins,
		StaticDir:        os.Getenv("STATIC_DIR"),
		WebContext:       normalizeWebContext(envOr("WEB_CONTEXT", os.Getenv("SONAR_WEB_CONTEXT"))),
		CacheEnabled:     cacheEnabled,
		OTelEndpoint:     strings.TrimSpace(os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")),
		OTelLocalStdout:  otelLocal,
	}
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func normalizeWebContext(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "/" {
		return ""
	}
	if !strings.HasPrefix(raw, "/") {
		raw = "/" + raw
	}
	return strings.TrimRight(raw, "/")
}
