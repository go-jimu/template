//go:build integration

package mysqltest_test

import (
	"testing"

	"github.com/go-jimu/template/internal/pkg/runtime/database/mysqltest"
)

// NewEngine serves a MySQL with migrations/mysql/schema.sql loaded.
func TestMySQLLoadsTheSchema(t *testing.T) {
	engine := mysqltest.NewEngine(t)
	if err := engine.Ping(); err != nil {
		t.Fatal(err)
	}
}
