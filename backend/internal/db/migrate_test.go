package db

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestApplyMigrationsGolangMigrateCompatibility(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping postgres migration test")
	}

	ctx := context.Background()
	pool, err := OpenPool(ctx, dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()

	// Ensure baseline exists and schema_migrations has a single golang-migrate style row.
	if err := ApplyMigrations(ctx, pool); err != nil {
		t.Fatalf("initial ApplyMigrations: %v", err)
	}

	var rows int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&rows); err != nil {
		t.Fatalf("count schema_migrations: %v", err)
	}
	if rows != 1 {
		t.Fatalf("expected 1 golang-migrate row in schema_migrations, got %d", rows)
	}

	// Running again against a single-row (latest, dirty=false) state must be a no-op
	// rather than re-running 000001_init.up.sql.
	if err := ApplyMigrations(ctx, pool); err != nil {
		t.Fatalf("idempotent ApplyMigrations after golang-migrate state: %v", err)
	}

	// Simulate an empty schema_migrations table on an already-migrated database.
	if _, err := pool.Exec(ctx, `DELETE FROM schema_migrations`); err != nil {
		t.Fatalf("clearing schema_migrations: %v", err)
	}
	if err := ApplyMigrations(ctx, pool); err != nil {
		t.Fatalf("baseline recovery ApplyMigrations: %v", err)
	}

	// Simulate dirty migration failure.
	if _, err := pool.Exec(ctx, `UPDATE schema_migrations SET dirty = TRUE`); err != nil {
		t.Fatalf("marking dirty: %v", err)
	}
	err = ApplyMigrations(ctx, pool)
	if err == nil || !strings.Contains(err.Error(), "is dirty") {
		t.Fatalf("expected dirty error, got: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE schema_migrations SET dirty = FALSE`); err != nil {
		t.Fatalf("restoring clean flag: %v", err)
	}
}
