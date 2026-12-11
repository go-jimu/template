//go:build integration

package postgrestest_test

import (
	"testing"

	"github.com/go-jimu/template/internal/pkg/runtime/database/postgrestest"
)

// NewPool serves a PostgreSQL with migrations/postgresql/schema.sql loaded.
func TestPostgreSQLLoadsTheSchema(t *testing.T) {
	pool := postgrestest.NewPool(t)
	if err := pool.Ping(t.Context()); err != nil {
		t.Fatal(err)
	}
}
