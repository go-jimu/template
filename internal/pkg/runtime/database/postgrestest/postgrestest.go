//go:build integration

// Package postgrestest starts PostgreSQL in Docker for integration tests, with
// migrations/postgresql/schema.sql loaded, and checks that schema.
//
// The schema checks run on a Server: Diff compares schema.sql with the
// merge-base schema.sql plus the patches added since (ChangeSince), table by
// table through the catalog; Violations reads the physical properties of a
// built schema from the catalog: logged tables, column types, identity
// columns, at most 16 indexes per table and 5 columns per index, and no
// foreign keys, triggers, views or routines.
package postgrestest

import (
	"context"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

// image is the PostgreSQL the integration tests run on.
const image = "postgres:18-alpine"

// NewPool starts PostgreSQL with the schema loaded and stops it when t ends.
func NewPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	_, file, _, _ := runtime.Caller(0)
	schema := filepath.Join(filepath.Dir(file), "../../../../../migrations/postgresql/schema.sql")
	container, err := postgres.Run(ctx, image,
		postgres.WithDatabase("jimu"),
		postgres.WithUsername("jimu"),
		postgres.WithPassword("jimu"),
		postgres.WithInitScripts(schema),
		postgres.BasicWaitStrategies(),
	)
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatal(err)
	}
	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}
