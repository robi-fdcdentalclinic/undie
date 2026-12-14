package plugins

import (
	"context"
	"strings"
	"sync"

	"github.com/gowok/gowok"
	gowokcfg "github.com/gowok/gowok/config"
	"github.com/gowok/plugins/cache"
	"github.com/gowok/plugins/opentelemetry"
	"github.com/gowok/plugins/policy"
	"github.com/gowok/plugins/validator"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/undie/undie/internal/config"
)

var (
	policyOnce sync.Once
	uniqueOnce sync.Once
)

// Configure initializes gowok/plugins (cache, validator, policy, openapi config, opentelemetry)
// inside gowok's lifecycle after gowok.Config and gowokcfg.ConfigMap are populated.
func Configure(ctx context.Context, cfg config.Config, pool *pgxpool.Pool) {
	gowokcfg.ConfigMap["cache"] = map[string]any{
		"default": map[string]any{
			"enabled": cfg.CacheEnabled,
			"driver":  "memory",
		},
	}

	gowokcfg.ConfigMap["openapi"] = map[string]any{
		"title":       "Undie Code Quality API",
		"description": "Undie Code Quality & Security Platform built with Go, gowok, and PostgreSQL.",
		"version":     "1.0.0-gowok",
		"base_path":   "/api",
		"schemes":     []string{"http", "https"},
		"security_definitions": map[string]any{
			"bearer": map[string]any{
				"type":         "apiKey",
				"field_name":   "Authorization",
				"value_source": "header",
			},
			"token": map[string]any{
				"type":         "apiKey",
				"field_name":   "X-Auth-Token",
				"value_source": "header",
			},
		},
	}

	exporters := []map[string]any{
		{
			"driver":   "prometheus",
			"enabled":  true,
			"endpoint": "/metrics/otel",
		},
	}
	if cfg.OTelEndpoint != "" {
		exporters = append(exporters, map[string]any{
			"driver":   "otlp",
			"enabled":  true,
			"insecure": !strings.HasPrefix(cfg.OTelEndpoint, "https://"),
			"endpoint": cfg.OTelEndpoint,
		})
	}
	if cfg.OTelLocalStdout {
		exporters = append(exporters, map[string]any{
			"driver":  "local",
			"enabled": true,
		})
	}
	gowokcfg.ConfigMap["opentelemetry"] = map[string]any{
		"name":      "undie",
		"exporters": exporters,
	}

	if cfg.CacheEnabled {
		cache.Configure(nil)
		gowok.Health.Add("cache", func() any {
			if _, ok := cache.Cache[any]().Get(); !ok {
				return map[string]string{"status": "DOWN"}
			}
			return map[string]string{"status": "UP"}
		})
	}

	ConfigureValidator(ctx, pool)
	policy.ConfigureRBAC()(ctx)
	EnsureRBACPolicies()
	opentelemetry.Configure()
}

// ConfigureValidator initializes gowok/plugins/validator with optional Postgres uniqueness checks.
func ConfigureValidator(ctx context.Context, pool *pgxpool.Pool) {
	uniqueOnce.Do(func() {
		if pool == nil {
			validator.Configure()(ctx)
			return
		}
		allowedTables := map[string]map[string]bool{
			"projects":      {"key": true},
			"users":         {"login": true},
			"portfolios":    {"key": true},
			"quality_gates": {"name": true},
		}
		validator.Configure(validator.WithDBUnique(func(table, column, value string) bool {
			cols, ok := allowedTables[table]
			if !ok || !cols[column] {
				return false
			}
			var exists bool
			err := pool.QueryRow(context.Background(), "SELECT EXISTS(SELECT 1 FROM "+table+" WHERE "+column+" = $1)", strings.TrimSpace(value)).Scan(&exists)
			return err == nil && !exists
		}))(ctx)
	})
}

// EnsureRBACPolicies seeds role-based authorization rules into gowok/plugins/policy (Casbin RBAC).
func EnsureRBACPolicies() {
	policyOnce.Do(func() {
		enf := policy.Enforcer()
		if enf == nil {
			return
		}
		_, _ = enf.GrantRole("admin", "user")

		for _, rule := range [][3]string{
			{"user", "projects", policy.ActionCreate},
			{"user", "tokens", policy.ActionCreate},
			{"user", "tokens", policy.ActionDelete},
			{"user", "issues", policy.ActionUpdate},
			{"user", "hotspots", policy.ActionUpdate},

			{"admin", "system", policy.ActionUpdate},
			{"admin", "audit", policy.ActionRead},
			{"admin", "oauth", policy.ActionCreate},
			{"admin", "oauth", policy.ActionDelete},
			{"admin", "users", policy.ActionCreate},
			{"admin", "groups", policy.ActionCreate},
			{"admin", "groups", policy.ActionUpdate},
			{"admin", "groups", policy.ActionDelete},
			{"admin", "templates", policy.ActionCreate},
			{"admin", "templates", policy.ActionUpdate},
			{"admin", "templates", policy.ActionDelete},
			{"admin", "projects", policy.ActionDelete},
			{"admin", "qualitygates", policy.ActionCreate},
			{"admin", "qualitygates", policy.ActionUpdate},
			{"admin", "qualitygates", policy.ActionDelete},
			{"admin", "rules", policy.ActionCreate},
			{"admin", "qualityprofiles", policy.ActionCreate},
			{"admin", "qualityprofiles", policy.ActionUpdate},
			{"admin", "webhooks", policy.ActionCreate},
			{"admin", "webhooks", policy.ActionDelete},
			{"admin", "scm", policy.ActionCreate},
			{"admin", "scm", policy.ActionDelete},
			{"admin", "portfolios", policy.ActionCreate},
			{"admin", "portfolios", policy.ActionUpdate},
			{"admin", "portfolios", policy.ActionDelete},
		} {
			_, _ = enf.Grant(rule[0], rule[1], rule[2])
		}
	})
}
