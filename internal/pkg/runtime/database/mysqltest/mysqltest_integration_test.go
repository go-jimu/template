//go:build integration

package mysqltest_test

import (
	"testing"

	"github.com/go-jimu/template/internal/pkg/runtime/database/mysqltest"
)

// NewPool serves a MySQL with migrations/mysql/schema.sql loaded.
func TestMySQLLoadsTheSchema(t *testing.T) {
	pool := mysqltest.NewPool(t)
	if err := pool.Ping(); err != nil {
		t.Fatal(err)
	}
}
