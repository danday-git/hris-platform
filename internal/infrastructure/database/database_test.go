package database_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/danday-git/hris-platform/internal/config"
	dbgen "github.com/danday-git/hris-platform/internal/db/gen"
	"github.com/danday-git/hris-platform/internal/infrastructure/database"
	"github.com/google/uuid"
)

func testDatabaseURL(t *testing.T) string {
	t.Helper()
	if u := os.Getenv("TEST_DATABASE_URL"); u != "" {
		return u
	}
	t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	return ""
}

func migrationsDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", "..", "migrations"))
	if err != nil {
		t.Fatalf("resolve migrations dir: %v", err)
	}
	return dir
}

func TestMigrationsAndDatabaseIntegration(t *testing.T) {
	dbURL := testDatabaseURL(t)
	ctx := context.Background()

	// 1. Rebuild the test schema and check the current version.
	mg, err := database.NewMigrator(dbURL, migrationsDir(t))
	if err != nil {
		t.Fatalf("NewMigrator failed: %v", err)
	}
	defer func() { _ = mg.Close() }()

	if err := mg.Down(); err != nil {
		t.Fatalf("initial Down failed: %v", err)
	}
	if err := mg.Up(); err != nil {
		t.Fatalf("Up failed: %v", err)
	}
	ver, dirty, err := mg.Version()
	if err != nil {
		t.Fatalf("Version failed: %v", err)
	}
	if dirty || ver != 15 {
		t.Fatalf("expected version 15 clean, got version=%d dirty=%v", ver, dirty)
	}
	// Idempotent Up
	if err := mg.Up(); err != nil {
		t.Fatalf("idempotent Up failed: %v", err)
	}

	// 2. Open pgx pool + SQLC Queries + HealthCheck.
	pg, err := database.NewPostgres(ctx, config.DatabaseConfig{
		URL:               dbURL,
		MaxConns:          5,
		MinConns:          1,
		MaxConnLifetime:   5 * time.Minute,
		MaxConnIdleTime:   time.Minute,
		HealthCheckPeriod: 30 * time.Second,
		ConnectTimeout:    5 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewPostgres failed: %v", err)
	}
	defer pg.Close()

	if err := pg.HealthCheck(ctx); err != nil {
		t.Fatalf("HealthCheck failed: %v", err)
	}
	if pg.Stats().MaxConns != 5 {
		t.Errorf("expected MaxConns=5, got %d", pg.Stats().MaxConns)
	}

	tid, cid := uuid.New(), uuid.New()
	for _, scope := range []string{tid.String() + ":" + cid.String(), "", tid.String() + ":" + cid.String(), ""} {
		scoped := ctx
		if scope != "" {
			scoped = database.WithCompany(ctx, tid, cid)
		}
		err = pg.Tx.WithinTransaction(scoped, func(ctx context.Context, _ *dbgen.Queries) error {
			tx, _ := database.TxFromContext(ctx)
			var got string
			err := tx.QueryRow(ctx, `SELECT current_setting('rukuno.company_scope')`).Scan(&got)
			if got != scope {
				t.Fatalf("pool: got %q, want %q", got, scope)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	// 3. Transaction rollback test: insert a tenant, force error, confirm not persisted.
	forcedErr := errors.New("force rollback")
	err = pg.Tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		tx, ok := database.TxFromContext(txCtx)
		if !ok {
			t.Fatal("expected active tx in context")
		}
		if _, err := tx.Exec(txCtx, `INSERT INTO tenants (slug, name) VALUES ('rollback-test', 'Rollback Test')`); err != nil {
			return err
		}
		// Ensure SQLC queries work inside the same transaction.
		if _, err := q.PingDatabase(txCtx); err != nil {
			return err
		}
		return forcedErr
	})
	if !errors.Is(err, forcedErr) {
		t.Fatalf("expected forcedErr, got %v", err)
	}

	var count int
	if err := pg.Pool.QueryRow(ctx, `SELECT count(*) FROM tenants WHERE slug = 'rollback-test'`).Scan(&count); err != nil {
		t.Fatalf("query tenants failed: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected rollback to leave 0 rows, got %d", count)
	}

	// 4. Transaction commit test.
	err = pg.Tx.WithinTransaction(ctx, func(txCtx context.Context, _ *dbgen.Queries) error {
		tx, _ := database.TxFromContext(txCtx)
		_, err := tx.Exec(txCtx, `INSERT INTO tenants (slug, name) VALUES ('commit-test', 'Commit Test')`)
		return err
	})
	if err != nil {
		t.Fatalf("commit transaction failed: %v", err)
	}
	if err := pg.Pool.QueryRow(ctx, `SELECT count(*) FROM tenants WHERE slug = 'commit-test'`).Scan(&count); err != nil {
		t.Fatalf("query tenants failed: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected commit to persist 1 row, got %d", count)
	}

	// Clean up inserted row.
	_, _ = pg.Pool.Exec(ctx, `DELETE FROM tenants WHERE slug = 'commit-test'`)
}
