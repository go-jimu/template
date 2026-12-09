//go:build integration

package infrastructure

import (
	"context"
	"fmt"
	"strings"
	"testing"

	outboxxorm "github.com/go-jimu/contrib/event/outbox/xorm"
	idempotencyxorm "github.com/go-jimu/contrib/idempotency/xorm"
	inboxxorm "github.com/go-jimu/contrib/message/inbox/xorm"
	jimuxorm "github.com/go-jimu/contrib/transaction/xorm"
	"xorm.io/xorm"
)

// Intent: the migrations build outbox_records as the Store's own Schema
// does: the same columns, types, collations, and indexes. A contrib release
// that changes Schema fails here until a migration follows it.
func TestMySQLOutboxMigrationsMatchStoreSchema(t *testing.T) {
	engine := newMySQLEngine(t)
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

	migrated, want := describeTable(t, engine, outboxxorm.DefaultTable), describeTable(t, engine, probe)
	if migrated != want {
		t.Fatalf("migrated %s:\n%s\nStore.Schema:\n%s", outboxxorm.DefaultTable, migrated, want)
	}
}

// Intent: the migrations build idempotency_records as the Store's own Schema
// does. A contrib release that changes Schema fails here until a migration
// follows it.
func TestMySQLIdempotencyMigrationsMatchStoreSchema(t *testing.T) {
	engine := newMySQLEngine(t)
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

	migrated, want := describeTable(t, engine, idempotencyxorm.DefaultTable), describeTable(t, engine, probe)
	if migrated != want {
		t.Fatalf("migrated %s:\n%s\nStore.Schema:\n%s", idempotencyxorm.DefaultTable, migrated, want)
	}
}

// Intent: the migrations build inbox_records as the Store's own Schema does.
// A contrib release that changes Schema fails here until a migration follows
// it.
func TestMySQLInboxMigrationsMatchStoreSchema(t *testing.T) {
	engine := newMySQLEngine(t)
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

	migrated, want := describeTable(t, engine, inboxxorm.DefaultTable), describeTable(t, engine, probe)
	if migrated != want {
		t.Fatalf("migrated %s:\n%s\nStore.Schema:\n%s", inboxxorm.DefaultTable, migrated, want)
	}
}

// describeTable lists table's collation, columns, and indexes from
// information_schema, one per line, leaving out names and comments.
func describeTable(t *testing.T, engine *xorm.Engine, table string) string {
	t.Helper()
	queries := []string{
		`SELECT table_collation AS v FROM information_schema.tables
		 WHERE table_schema = DATABASE() AND table_name = ?`,
		`SELECT CONCAT_WS(' ', column_name, column_type, is_nullable, IFNULL(collation_name, '-')) AS v
		 FROM information_schema.columns
		 WHERE table_schema = DATABASE() AND table_name = ? ORDER BY ordinal_position`,
		`SELECT CONCAT_WS(' ', index_name, non_unique, GROUP_CONCAT(column_name ORDER BY seq_in_index)) AS v
		 FROM information_schema.statistics
		 WHERE table_schema = DATABASE() AND table_name = ?
		 GROUP BY index_name, non_unique ORDER BY index_name`,
	}
	var lines []string
	for _, query := range queries {
		rows, err := engine.QueryString(query, table)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) == 0 {
			t.Fatalf("no schema rows for table %s", table)
		}
		for _, row := range rows {
			lines = append(lines, fmt.Sprint(row["v"]))
		}
	}
	return strings.Join(lines, "\n")
}
