//go:build integration

package outbox_test

import (
	"context"
	"testing"

	outboxmysql "github.com/go-jimu/contrib/event/outbox/mysql"
	jimumysql "github.com/go-jimu/contrib/transaction/mysql"
	"github.com/go-jimu/template/internal/pkg/runtime/database/mysqltest"
)

// schema.sql builds outbox_records as the contrib Store's own Schema does.
func TestMySQLOutboxSchemaMatchesStore(t *testing.T) {
	pool := mysqltest.NewPool(t)
	db, err := jimumysql.New(pool)
	if err != nil {
		t.Fatal(err)
	}
	const probe = "outbox_records_schema_probe"
	store, err := outboxmysql.New(db, outboxmysql.WithTable(probe))
	if err != nil {
		t.Fatal(err)
	}
	if err = store.CreateTable(context.Background()); err != nil {
		t.Fatal(err)
	}

	got, want := mysqltest.DescribeTable(t, pool, outboxmysql.DefaultTable), mysqltest.DescribeTable(t, pool, probe)
	if got != want {
		t.Fatalf("schema.sql %s:\n%s\nStore.Schema:\n%s", outboxmysql.DefaultTable, got, want)
	}
}
