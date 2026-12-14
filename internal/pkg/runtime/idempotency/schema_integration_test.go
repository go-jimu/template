//go:build integration

package idempotency_test

import (
	"context"
	"testing"

	idempotencymysql "github.com/go-jimu/contrib/idempotency/mysql"
	jimumysql "github.com/go-jimu/contrib/transaction/mysql"
	"github.com/go-jimu/template/internal/pkg/runtime/database/mysqltest"
)

// schema.sql builds idempotency_records as the contrib Store's own Schema does.
func TestMySQLIdempotencySchemaMatchesStore(t *testing.T) {
	pool := mysqltest.NewPool(t)
	db, err := jimumysql.New(pool)
	if err != nil {
		t.Fatal(err)
	}
	const probe = "idempotency_records_schema_probe"
	store, err := idempotencymysql.New(db, idempotencymysql.WithTable(probe))
	if err != nil {
		t.Fatal(err)
	}
	if err = store.CreateTable(context.Background()); err != nil {
		t.Fatal(err)
	}

	got, want := mysqltest.DescribeTable(t, pool, idempotencymysql.DefaultTable), mysqltest.DescribeTable(t, pool, probe)
	if got != want {
		t.Fatalf("schema.sql %s:\n%s\nStore.Schema:\n%s", idempotencymysql.DefaultTable, got, want)
	}
}
