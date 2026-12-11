//go:build integration

package messagebus_test

import (
	"context"
	"testing"

	inboxxorm "github.com/go-jimu/contrib/message/inbox/xorm"
	jimuxorm "github.com/go-jimu/contrib/transaction/xorm"
	"github.com/go-jimu/template/internal/pkg/runtime/database/mysqltest"
)

// schema.sql builds inbox_records as the contrib Store's own Schema does.
func TestMySQLInboxSchemaMatchesStore(t *testing.T) {
	engine := mysqltest.NewEngine(t)
	db, err := jimuxorm.New(engine)
	if err != nil {
		t.Fatal(err)
	}
	const probe = "inbox_records_schema_probe"
	store, err := inboxxorm.New(db, inboxxorm.WithTable(probe))
	if err != nil {
		t.Fatal(err)
	}
	if err = store.CreateTable(context.Background()); err != nil {
		t.Fatal(err)
	}

	got, want := mysqltest.DescribeTable(t, engine, inboxxorm.DefaultTable), mysqltest.DescribeTable(t, engine, probe)
	if got != want {
		t.Fatalf("schema.sql %s:\n%s\nStore.Schema:\n%s", inboxxorm.DefaultTable, got, want)
	}
}
