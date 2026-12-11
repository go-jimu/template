//go:build integration

package idempotency_test

import (
	"context"
	"testing"

	idempotencypgx "github.com/go-jimu/contrib/idempotency/pgx"
	jimupgx "github.com/go-jimu/contrib/transaction/pgx"
	"github.com/go-jimu/template/internal/pkg/runtime/database/postgrestest"
)

// schema.sql builds idempotency_records as the contrib Store's own Schema does.
func TestPostgreSQLIdempotencySchemaMatchesStore(t *testing.T) {
	pool := postgrestest.NewPool(t)
	db, err := jimupgx.New(pool)
	if err != nil {
		t.Fatal(err)
	}
	const probe = "idempotency_records_schema_probe"
	store, err := idempotencypgx.New(db, idempotencypgx.WithTable(probe))
	if err != nil {
		t.Fatal(err)
	}
	if err = store.CreateTable(context.Background()); err != nil {
		t.Fatal(err)
	}

	got, want := postgrestest.DescribeTable(t, pool, idempotencypgx.DefaultTable), postgrestest.DescribeTable(t, pool, probe)
	if got != want {
		t.Fatalf("schema.sql %s:\n%s\nStore.Schema:\n%s", idempotencypgx.DefaultTable, got, want)
	}
}
