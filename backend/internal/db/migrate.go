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

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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

	currentVersion, err := readMigrationState(ctx, conn)
	if err != nil {
		return err
	}

	if currentVersion == 0 {
		baseline, err := detectSchemaBaseline(ctx, conn)
		if err != nil {
			return fmt.Errorf("detecting existing schema baseline: %w", err)
		}
		if baseline > 0 {
			if err := recordSingleMigrationVersion(ctx, conn, baseline); err != nil {
				return fmt.Errorf("recording baseline migration %d: %w", baseline, err)
			}
			currentVersion = baseline
		}
	}

	for _, mf := range files {
		if mf.version <= currentVersion {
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
		if _, recErr := tx.Exec(ctx, `DELETE FROM schema_migrations`); recErr != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("clearing schema_migrations for %d: %w", mf.version, recErr)
		}
		if _, recErr := tx.Exec(ctx, `INSERT INTO schema_migrations (version, dirty) VALUES ($1, FALSE)`, mf.version); recErr != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("recording migration %d: %w", mf.version, recErr)
		}
		if commitErr := tx.Commit(ctx); commitErr != nil {
			return fmt.Errorf("committing migration %d: %w", mf.version, commitErr)
		}
		currentVersion = mf.version
		slog.Info("applied database migration", "version", mf.version, "file", mf.name)
	}
	return nil
}

type sqlQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func readMigrationState(ctx context.Context, q sqlQuerier) (int64, error) {
	rows, err := q.Query(ctx, `SELECT version, dirty FROM schema_migrations ORDER BY version DESC`)
	if err != nil {
		return 0, fmt.Errorf("reading schema_migrations: %w", err)
	}
	defer rows.Close()

	var maxVer int64
	for rows.Next() {
		var v int64
		var dirty bool
		if err := rows.Scan(&v, &dirty); err != nil {
			return 0, fmt.Errorf("scanning schema_migrations: %w", err)
		}
		if dirty {
			return 0, fmt.Errorf("migration %d is dirty; fix manually before starting", v)
		}
		if v > maxVer {
			maxVer = v
		}
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("iterating schema_migrations: %w", err)
	}
	return maxVer, nil
}

func recordSingleMigrationVersion(ctx context.Context, q sqlQuerier, version int64) error {
	if _, err := q.Exec(ctx, `DELETE FROM schema_migrations`); err != nil {
		return err
	}
	_, err := q.Exec(ctx, `INSERT INTO schema_migrations (version, dirty) VALUES ($1, FALSE)`, version)
	return err
}

// detectSchemaBaseline infers the highest migration already present when schema_migrations is empty
// (for databases bootstrapped via raw psql before schema_migrations existed).
func detectSchemaBaseline(ctx context.Context, q sqlQuerier) (int64, error) {
	checks := []struct {
		version int64
		query   string
	}{
		{8, `SELECT to_regclass('public.idx_analyses_branch_created') IS NOT NULL`},
		{7, `SELECT to_regclass('public.project_quality_profiles') IS NOT NULL`},
		{6, `SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema = 'public' AND table_name = 'components' AND column_name = 'duplicated_blocks')`},
		{5, `SELECT to_regclass('public.notifications') IS NOT NULL`},
		{4, `SELECT to_regclass('public.oauth_providers') IS NOT NULL`},
		{3, `SELECT to_regclass('public.portfolios') IS NOT NULL`},
		{2, `SELECT to_regclass('public.scm_integrations') IS NOT NULL`},
		{1, `SELECT to_regclass('public.users') IS NOT NULL`},
	}
	for _, c := range checks {
		var present bool
		if err := q.QueryRow(ctx, c.query).Scan(&present); err != nil {
			return 0, err
		}
		if present {
			return c.version, nil
		}
	}
	return 0, nil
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
