//go:build integration

package outbox_test

import (
	"context"
	"testing"

	outboxxorm "github.com/go-jimu/contrib/event/outbox/xorm"
	jimuxorm "github.com/go-jimu/contrib/transaction/xorm"
	"github.com/go-jimu/template/internal/pkg/runtime/database/mysqltest"
)

// schema.sql builds outbox_records as the contrib Store's own Schema does.
func TestMySQLOutboxSchemaMatchesStore(t *testing.T) {
	engine := mysqltest.NewEngine(t)
	db, err := jimuxorm.New(engine)
	if err != nil {
		t.Fatal(err)
	}
	const probe = "outbox_records_schema_probe"
	store, err := outboxxorm.New(db, outboxxorm.WithTable(probe))
	if err != nil {
		t.Fatal(err)
	}
	if err = store.CreateTable(context.Background()); err != nil {
		t.Fatal(err)
	}

	got, want := mysqltest.DescribeTable(t, engine, outboxxorm.DefaultTable), mysqltest.DescribeTable(t, engine, probe)
	if got != want {
		t.Fatalf("schema.sql %s:\n%s\nStore.Schema:\n%s", outboxxorm.DefaultTable, got, want)
	}
}
