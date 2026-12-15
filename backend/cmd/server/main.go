package main

import (
	"context"
	"log/slog"
	"os"
	"strconv"
	"strings"

	"github.com/gowok/fp/some"
	"github.com/gowok/gowok"
	gowokcfg "github.com/gowok/gowok/config"
	"github.com/undie/undie/internal/api"
	"github.com/undie/undie/internal/ce"
	"github.com/undie/undie/internal/config"
	"github.com/undie/undie/internal/db"
	"github.com/undie/undie/internal/plugins"
	"github.com/undie/undie/internal/store"
	"github.com/undie/undie/internal/ui"
)

func main() {
	cfg := config.Load()
	if cfg.AuthSecret == config.DefaultDevAuthSecret {
		if cfg.Env == "production" {
			slog.Error("AUTH_SECRET must be set to a unique random secret when UNDIE_ENV=production")
			os.Exit(1)
		}
		slog.Warn("using default development AUTH_SECRET; set AUTH_SECRET before exposing publicly")
	}
	gcfg := buildGowokConfig(cfg)

	rootCtx := context.Background()
	pool, err := db.OpenPool(rootCtx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("failed to connect to postgres", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := db.ApplyMigrations(rootCtx, pool); err != nil {
		slog.Error("failed to apply database migrations", "error", err)
		os.Exit(1)
	}

	st := store.New(pool, cfg.AuthSecret)
	if cfg.ReadDatabaseURL != "" && cfg.ReadDatabaseURL != cfg.DatabaseURL {
		readPool, err := db.OpenPool(rootCtx, cfg.ReadDatabaseURL)
		if err != nil {
			slog.Warn("failed to connect to read replica, falling back to primary", "error", err)
		} else {
			defer readPool.Close()
			st.WithReadPool(readPool)
			slog.Info("read-replica pool configured for dashboard and history queries")
		}
	}
	if err := st.BootstrapDefaults(rootCtx, cfg.DefaultAdminPass); err != nil {
		slog.Error("failed to bootstrap defaults", "error", err)
		os.Exit(1)
	}

	engine := ce.NewEngine(st, cfg.CEWorkers)
	srv := api.NewServer(st, engine, cfg.AuthSecret).WithWebContext(cfg.WebContext)

	var ceCancel context.CancelFunc
	// Register routes and start Compute Engine in OnStarting so gowok's Web middlewares
	// (CORS, RequestID, BodyLimit, Timeout, Log) are already attached to HttpServeMux.
	gowok.Hooks.SetOnStarting(func() {
		plugins.Configure(context.Background(), cfg, pool)
		gowok.Health.Add("postgres", func() any {
			if err := pool.Ping(context.Background()); err != nil {
				return map[string]string{"status": "DOWN", "error": err.Error()}
			}
			return map[string]string{"status": "UP"}
		})
		srv.RegisterRoutes(gowok.Web.HttpServeMux)
		ui.RegisterSPA(gowok.Web.HttpServeMux)

		ceCtx, cancel := context.WithCancel(context.Background())
		ceCancel = cancel
		engine.Start(ceCtx)
	})
	gowok.Hooks.SetOnStopped(func() {
		if ceCancel != nil {
			ceCancel()
		}
		engine.Wait()
	})

	slog.Info("starting undie server with gowok", "addr", gcfg.Web.Host, "workers", cfg.CEWorkers)
	gowok.Run(gcfg)
}

func buildGowokConfig(cfg config.Config) gowokcfg.Config {
	return gowokcfg.Config{
		Web: gowokcfg.Web{
			Enabled: true,
			Host:    cfg.HTTPAddr,
			Log: some.Of(gowokcfg.WebLog{
				Enabled: true,
			}),
			Cors: some.Of(gowokcfg.WebCors{
				Enabled:      true,
				AllowOrigins: strings.Join(cfg.CORSOrigins, ","),
				AllowMethods: "GET,POST,PUT,PATCH,DELETE,OPTIONS",
				AllowHeaders: "Authorization,Content-Type,X-Auth-Token",
			}),
			RequestID: some.Of(gowokcfg.WebRequestID{
				Enabled: true,
				Header:  "X-Request-ID",
			}),
			BodyLimit: some.Of(gowokcfg.WebBodyLimit{
				Enabled: true,
				Limit:   32 << 20, // 32 MiB for source snapshots & SARIF reports
			}),
		},
		Security: gowokcfg.Security{
			Secret: cfg.AuthSecret,
		},
		Others: map[string]any{
			"ce_workers": strconv.Itoa(cfg.CEWorkers),
		},
	}
}
