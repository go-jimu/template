//go:build integration

package mysqltest_test

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-jimu/template/internal/pkg/database/mysqltest"
)

// migrations is the directory of the database the schema checks cover.
const migrations = "../../../../migrations/mysql"

// schema.sql equals the merge-base schema plus the patches added since and keeps
// the physical conventions; both checks reject a fixture that breaks them.
//
// SCHEMA_BASE names the branch the change merges into, origin/HEAD by default;
// without a merge-base with it, as in a clone without history, the replay
// check skips.
func TestMySQLSchema(t *testing.T) {
	server := mysqltest.NewServer(t)

	t.Run("patches since the merge-base build schema.sql", func(t *testing.T) {
		base := cmp.Or(os.Getenv("SCHEMA_BASE"), "origin/HEAD")
		change, err := mysqltest.ChangeSince(t.Context(), migrations, base)
		if errors.Is(err, mysqltest.ErrNoMergeBase) {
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
		change := mysqltest.Change{
			Base:    read(t, "testdata", "replay", "base.sql"),
			Patches: []mysqltest.Patch{{Name: "add_email.sql", SQL: read(t, "testdata", "replay", "add_email.sql")}},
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
			"table legacy uses engine MyISAM",
			"table legacy uses collation latin1_swedish_ci",
			"column payment.nickname uses collation latin1_swedish_ci",
			"column payment.amount is float",
			"column payment.state is enum",
			"column payment.paid_at is datetime",
			"index payment.idx_wide covers 6 columns",
			"table payment declares foreign key fk_payment_account",
			"trigger payment_touch on payment",
			"view payment_total",
			"PROCEDURE payment_purge",
			"event payment_expire",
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
