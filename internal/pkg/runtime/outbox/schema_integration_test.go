//go:build integration

package outbox_test

import (
	"context"
	"testing"

	outboxpgx "github.com/go-jimu/contrib/event/outbox/pgx"
	jimupgx "github.com/go-jimu/contrib/transaction/pgx"
	"github.com/go-jimu/template/internal/pkg/runtime/database/postgrestest"
)

// schema.sql builds outbox_records as the contrib Store's own Schema does.
func TestPostgreSQLOutboxSchemaMatchesStore(t *testing.T) {
	pool := postgrestest.NewPool(t)
	db, err := jimupgx.New(pool)
	if err != nil {
		t.Fatal(err)
	}
	const probe = "outbox_records_schema_probe"
	store, err := outboxpgx.New(db, outboxpgx.WithTable(probe))
	if err != nil {
		t.Fatal(err)
	}
	if err = store.CreateTable(context.Background()); err != nil {
		t.Fatal(err)
	}

	got, want := postgrestest.DescribeTable(t, pool, outboxpgx.DefaultTable), postgrestest.DescribeTable(t, pool, probe)
	if got != want {
		t.Fatalf("schema.sql %s:\n%s\nStore.Schema:\n%s", outboxpgx.DefaultTable, got, want)
	}
}
