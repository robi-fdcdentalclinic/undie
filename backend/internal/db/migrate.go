package db

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

type migrationFile struct {
	version int64
	name    string
	path    string
}

// ApplyMigrations applies pending *.up.sql files using a golang-migrate compatible schema_migrations table.
func ApplyMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	dir := findMigrationsDir()
	if dir == "" {
		return nil
	}

	files, err := loadUpMigrations(dir)
	if err != nil || len(files) == 0 {
		return err
	}

	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquiring migration connection: %w", err)
	}
	defer conn.Release()

	const migrationLockID int64 = 78945612
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, migrationLockID); err != nil {
		return fmt.Errorf("acquiring migration lock: %w", err)
	}
	defer func() { _, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, migrationLockID) }()

	if _, err := conn.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version BIGINT NOT NULL PRIMARY KEY,
			dirty BOOLEAN NOT NULL DEFAULT FALSE
		)
	`); err != nil {
		return fmt.Errorf("ensuring schema_migrations table: %w", err)
	}

	// If an existing database was bootstrapped via raw psql before schema_migrations existed,
	// mark baseline migrations (1..5) as applied rather than re-running CREATE TABLE.
	var count int
	var hasNotifications bool
	_ = conn.QueryRow(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&count)
	_ = conn.QueryRow(ctx, `SELECT to_regclass('public.notifications') IS NOT NULL`).Scan(&hasNotifications)
	if count == 0 && hasNotifications {
		for _, mf := range files {
			if mf.version <= 5 {
				if _, err := conn.Exec(ctx, `INSERT INTO schema_migrations (version, dirty) VALUES ($1, FALSE) ON CONFLICT DO NOTHING`, mf.version); err != nil {
					return fmt.Errorf("recording baseline migration %d: %w", mf.version, err)
				}
			}
		}
	}

	for _, mf := range files {
		var dirty bool
		err := conn.QueryRow(ctx, `SELECT dirty FROM schema_migrations WHERE version = $1`, mf.version).Scan(&dirty)
		if err == nil {
			if dirty {
				return fmt.Errorf("migration %d (%s) is dirty; fix manually before starting", mf.version, mf.name)
			}
			continue
		}

		sqlBytes, readErr := os.ReadFile(mf.path)
		if readErr != nil {
			return fmt.Errorf("reading migration %s: %w", mf.name, readErr)
		}

		tx, txErr := conn.Begin(ctx)
		if txErr != nil {
			return fmt.Errorf("beginning migration %d tx: %w", mf.version, txErr)
		}
		if _, execErr := tx.Exec(ctx, string(sqlBytes)); execErr != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("applying migration %d (%s): %w", mf.version, mf.name, execErr)
		}
		if _, recErr := tx.Exec(ctx, `INSERT INTO schema_migrations (version, dirty) VALUES ($1, FALSE) ON CONFLICT (version) DO UPDATE SET dirty = FALSE`, mf.version); recErr != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("recording migration %d: %w", mf.version, recErr)
		}
		if commitErr := tx.Commit(ctx); commitErr != nil {
			return fmt.Errorf("committing migration %d: %w", mf.version, commitErr)
		}
		slog.Info("applied database migration", "version", mf.version, "file", mf.name)
	}
	return nil
}

func findMigrationsDir() string {
	candidates := []string{
		strings.TrimSpace(os.Getenv("MIGRATIONS_DIR")),
		"migrations",
		"../migrations",
		"../../migrations",
		"../../../migrations",
	}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		info, err := os.Stat(c)
		if err == nil && info.IsDir() {
			return c
		}
	}
	return ""
}

func loadUpMigrations(dir string) ([]migrationFile, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("reading migrations dir %s: %w", dir, err)
	}
	var out []migrationFile
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".up.sql") {
			continue
		}
		parts := strings.SplitN(entry.Name(), "_", 2)
		v, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil {
			continue
		}
		out = append(out, migrationFile{
			version: v,
			name:    entry.Name(),
			path:    filepath.Join(dir, entry.Name()),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].version < out[j].version })
	return out, nil
}
