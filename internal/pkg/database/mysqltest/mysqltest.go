//go:build integration

// Package mysqltest starts MySQL in Docker for integration tests, with the
// repository's migrations applied.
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

// NewEngine starts MySQL 8.4 with every migration applied in file-name order and
// stops it when t ends.
func NewEngine(t *testing.T) *xorm.Engine {
	t.Helper()
	ctx := context.Background()
	_, file, _, _ := runtime.Caller(0)
	migrations, err := filepath.Glob(filepath.Join(filepath.Dir(file), "../../../../migrations/*.sql"))
	if err != nil || len(migrations) == 0 {
		t.Fatalf("migrations = %v, %v", migrations, err)
	}
	container, err := mysql.Run(ctx, "mysql:8.4",
		mysql.WithDatabase("jimu"),
		mysql.WithUsername("jimu"),
		mysql.WithPassword("jimu"),
		mysql.WithScripts(migrations...),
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
