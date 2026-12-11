//go:build integration

package postgrestest_test

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-jimu/template/internal/pkg/runtime/database/postgrestest"
)

// migrations is the directory of the database the schema checks cover.
const migrations = "../../../../../migrations/postgresql"

// schema.sql equals the schema at the merge-base with SCHEMA_BASE (origin/HEAD by default, skipped without one) plus the patches added since, and keeps the physical conventions that the fixtures break.
func TestPostgreSQLSchema(t *testing.T) {
	server := postgrestest.NewServer(t)

	t.Run("patches since the merge-base build schema.sql", func(t *testing.T) {
		base := cmp.Or(os.Getenv("SCHEMA_BASE"), "origin/HEAD")
		change, err := postgrestest.ChangeSince(t.Context(), migrations, base)
		if errors.Is(err, postgrestest.ErrNoMergeBase) {
			t.Skipf("%v; set SCHEMA_BASE to the branch this change merges into, such as origin/main, with its history fetched", err)
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, diff := range server.Diff(t, change) {
			t.Error(diff)
		}
	})

	t.Run("schema.sql keeps the physical conventions", func(t *testing.T) {
		for _, violation := range server.Violations(t, read(t, migrations, "schema.sql")) {
			t.Error(violation)
		}
	})

	t.Run("a patch that schema.sql does not match fails the replay", func(t *testing.T) {
		change := postgrestest.Change{
			Base:    read(t, "testdata", "replay", "base.sql"),
			Patches: []postgrestest.Patch{{Name: "add_email.sql", SQL: read(t, "testdata", "replay", "add_email.sql")}},
		}
		change.Current = read(t, "testdata", "replay", "consistent.sql")
		if diffs := server.Diff(t, change); len(diffs) != 0 {
			t.Fatalf("consistent fixture: diffs = %q, want none", diffs)
		}
		change.Current = read(t, "testdata", "replay", "inconsistent.sql")
		diffs := server.Diff(t, change)
		if len(diffs) != 1 || !strings.HasPrefix(diffs[0], "table account:") {
			t.Fatalf("inconsistent fixture: diffs = %q, want one for table account", diffs)
		}
	})

	t.Run("a schema outside the physical conventions fails", func(t *testing.T) {
		violations := strings.Join(server.Violations(t, read(t, "testdata", "violations.sql")), "\n")
		for _, want := range []string{
			"table legacy is not logged",
			"column payment.nickname is character varying",
			"column payment.amount is double precision",
			"column payment.state is payment_state",
			"column payment.paid_at is timestamp without time zone",
			"column payment.serial_no takes its default from a sequence",
			"index payment.idx_wide covers 6 columns",
			"table payment declares foreign key fk_payment_account",
			"trigger payment_touch on payment",
			"view payment_total",
			"FUNCTION payment_touch_row",
			"PROCEDURE payment_purge",
		} {
			if !strings.Contains(violations, want) {
				t.Errorf("violations lack %q:\n%s", want, violations)
			}
		}
	})
}

func read(t *testing.T, elem ...string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(elem...))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
