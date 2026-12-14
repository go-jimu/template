//go:build integration

package messagebus_test

import (
	"context"
	"testing"

	inboxmysql "github.com/go-jimu/contrib/message/inbox/mysql"
	jimumysql "github.com/go-jimu/contrib/transaction/mysql"
	"github.com/go-jimu/template/internal/pkg/runtime/database/mysqltest"
)

// schema.sql builds inbox_records as the contrib Store's own Schema does.
func TestMySQLInboxSchemaMatchesStore(t *testing.T) {
	pool := mysqltest.NewPool(t)
	db, err := jimumysql.New(pool)
	if err != nil {
		t.Fatal(err)
	}
	const probe = "inbox_records_schema_probe"
	store, err := inboxmysql.New(db, inboxmysql.WithTable(probe))
	if err != nil {
		t.Fatal(err)
	}
	if err = store.CreateTable(context.Background()); err != nil {
		t.Fatal(err)
	}

	got, want := mysqltest.DescribeTable(t, pool, inboxmysql.DefaultTable), mysqltest.DescribeTable(t, pool, probe)
	if got != want {
		t.Fatalf("schema.sql %s:\n%s\nStore.Schema:\n%s", inboxmysql.DefaultTable, got, want)
	}
}
