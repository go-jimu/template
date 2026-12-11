//go:build integration

// Package mysqltest starts MySQL in Docker for integration tests, with
// migrations/mysql/schema.sql loaded, and checks that schema.
//
// The schema checks run on a Server: Diff compares schema.sql with the
// merge-base schema.sql plus the patches added since (ChangeSince), table by
// table through SHOW CREATE TABLE; Violations reads the physical properties
// of a built schema from information_schema: InnoDB, utf8mb4 collations,
// column types, at most 16 indexes per table and 5 columns per index, and no
// foreign keys, triggers, views, routines or events.
package mysqltest

import (
	"context"
	"path/filepath"
	"runtime"
	"testing"

	_ "github.com/go-sql-driver/mysql" // registers the "mysql" driver
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/mysql"
	"xorm.io/xorm"
)

// NewEngine starts MySQL 8.4 with the schema loaded and stops it when t ends.
func NewEngine(t *testing.T) *xorm.Engine {
	t.Helper()
	ctx := context.Background()
	_, file, _, _ := runtime.Caller(0)
	schema := filepath.Join(filepath.Dir(file), "../../../../../migrations/mysql/schema.sql")
	container, err := mysql.Run(ctx, "mysql:8.4",
		mysql.WithDatabase("jimu"),
		mysql.WithUsername("jimu"),
		mysql.WithPassword("jimu"),
		mysql.WithScripts(schema),
	)
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatal(err)
	}
	dsn, err := container.ConnectionString(ctx, "charset=utf8mb4", "parseTime=true", "loc=UTC")
	if err != nil {
		t.Fatal(err)
	}
	engine, err := xorm.NewEngine("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = engine.Close() })
	return engine
}
