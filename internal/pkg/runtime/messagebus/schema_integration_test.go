//go:build integration

package messagebus_test

import (
	"context"
	"testing"

	inboxpgx "github.com/go-jimu/contrib/message/inbox/pgx"
	jimupgx "github.com/go-jimu/contrib/transaction/pgx"
	"github.com/go-jimu/template/internal/pkg/runtime/database/postgrestest"
)

// schema.sql builds inbox_records as the contrib Store's own Schema does.
func TestPostgreSQLInboxSchemaMatchesStore(t *testing.T) {
	pool := postgrestest.NewPool(t)
	db, err := jimupgx.New(pool)
	if err != nil {
		t.Fatal(err)
	}
	const probe = "inbox_records_schema_probe"
	store, err := inboxpgx.New(db, inboxpgx.WithTable(probe))
	if err != nil {
		t.Fatal(err)
	}
	if err = store.CreateTable(context.Background()); err != nil {
		t.Fatal(err)
	}

	got, want := postgrestest.DescribeTable(t, pool, inboxpgx.DefaultTable), postgrestest.DescribeTable(t, pool, probe)
	if got != want {
		t.Fatalf("schema.sql %s:\n%s\nStore.Schema:\n%s", inboxpgx.DefaultTable, got, want)
	}
}
