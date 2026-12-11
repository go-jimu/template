//go:build integration

package idempotency_test

import (
	"context"
	"testing"

	idempotencyxorm "github.com/go-jimu/contrib/idempotency/xorm"
	jimuxorm "github.com/go-jimu/contrib/transaction/xorm"
	"github.com/go-jimu/template/internal/pkg/runtime/database/mysqltest"
)

// schema.sql builds idempotency_records as the contrib Store's own Schema does.
func TestMySQLIdempotencySchemaMatchesStore(t *testing.T) {
	engine := mysqltest.NewEngine(t)
	db, err := jimuxorm.New(engine)
	if err != nil {
		t.Fatal(err)
	}
	const probe = "idempotency_records_schema_probe"
	store, err := idempotencyxorm.New(db, idempotencyxorm.WithTable(probe))
	if err != nil {
		t.Fatal(err)
	}
	if err = store.CreateTable(context.Background()); err != nil {
		t.Fatal(err)
	}

	got, want := mysqltest.DescribeTable(t, engine, idempotencyxorm.DefaultTable), mysqltest.DescribeTable(t, engine, probe)
	if got != want {
		t.Fatalf("schema.sql %s:\n%s\nStore.Schema:\n%s", idempotencyxorm.DefaultTable, got, want)
	}
}
