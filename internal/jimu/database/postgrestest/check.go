//go:build integration

package postgrestest

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Diff builds the merge-base schema plus the added patches and the current schema in two databases, and describes every table where they differ.
func (s *Server) Diff(t *testing.T, change Change) []string {
	t.Helper()
	replayed, err := s.Database(t, change.Base)
	if err != nil {
		return []string{fmt.Sprintf("schema.sql at the merge-base fails on an empty database: %v", err)}
	}
	for _, patch := range change.Patches {
		if !hasStatements(patch.SQL) {
			continue
		}
		if _, err := replayed.Exec(context.Background(), patch.SQL); err != nil {
			return []string{fmt.Sprintf("patches/%s fails on the merge-base schema: %v; correct its added statements so they run after the earlier ones", patch.Name, err)}
		}
	}
	current, err := s.Database(t, change.Current)
	if err != nil {
		return []string{fmt.Sprintf("schema.sql fails on an empty database: %v; correct the statement", err)}
	}
	want, got := tables(t, replayed), tables(t, current)
	var diffs []string
	for _, table := range sortedKeys(want, got) {
		if want[table] == got[table] {
			continue
		}
		diffs = append(diffs, fmt.Sprintf(
			"table %s: the merge-base schema.sql plus the patches added since builds the - lines, schema.sql the + lines:\n%s"+
				"Make them build the same table: append the statement that takes the merge-base to schema.sql to a patch in patches/, or correct schema.sql",
			table, lineDiff(want[table], got[table])))
	}
	return diffs
}

// Violations builds script in a fresh database and describes every physical property the catalog reports outside the conventions.
func (s *Server) Violations(t *testing.T, script string) []string {
	t.Helper()
	db, err := s.Database(t, script)
	if err != nil {
		return []string{fmt.Sprintf("the schema fails on an empty database: %v; correct the statement", err)}
	}
	var violations []string
	for _, check := range physicalChecks {
		for _, row := range queryRows(t, db, check.query) {
			values := make([]any, len(row))
			for i, value := range row {
				values[i] = value
			}
			violations = append(violations, fmt.Sprintf(check.format, values...))
		}
	}
	return violations
}

type physicalCheck struct {
	query  string
	format string
}

var physicalChecks = []physicalCheck{
	{
		`SELECT relname FROM pg_class
		 WHERE relnamespace = current_schema()::regnamespace AND relkind IN ('r', 'p') AND relpersistence <> 'p'`,
		"table %s is not logged; tables survive a crash: drop UNLOGGED or TEMPORARY",
	},
	{
		`SELECT c.relname, a.attname, format_type(a.atttypid, NULL)
		 FROM pg_attribute a
		 JOIN pg_class c ON c.oid = a.attrelid
		 JOIN pg_type t ON t.oid = a.atttypid
		 WHERE c.relnamespace = current_schema()::regnamespace AND c.relkind IN ('r', 'p')
		 AND a.attnum > 0 AND NOT a.attisdropped
		 AND (t.typname IN ('float4', 'float8', 'money', 'timestamp', 'timetz', 'bpchar', 'varchar') OR t.typtype = 'e')
		 ORDER BY c.relname, a.attnum`,
		"column %s.%s is %s; columns hold NUMERIC or integers for numbers, a SMALLINT code or TEXT for a choice, TIMESTAMPTZ or DATE for time, UUID for a UUID, and TEXT with a CHECK on char_length for text: change its type",
	},
	{
		`SELECT c.relname, a.attname
		 FROM pg_attrdef d
		 JOIN pg_attribute a ON a.attrelid = d.adrelid AND a.attnum = d.adnum
		 JOIN pg_class c ON c.oid = d.adrelid
		 WHERE c.relnamespace = current_schema()::regnamespace AND pg_get_expr(d.adbin, d.adrelid) LIKE 'nextval(%'
		 ORDER BY c.relname, a.attnum`,
		"column %s.%s takes its default from a sequence; generated keys are identity columns: declare GENERATED ALWAYS AS IDENTITY in place of SERIAL",
	},
	{
		`SELECT c.relname, COUNT(*) FROM pg_index i JOIN pg_class c ON c.oid = i.indrelid
		 WHERE c.relnamespace = current_schema()::regnamespace GROUP BY c.relname HAVING COUNT(*) > 16`,
		"table %s has %s indexes; a table keeps at most 16: drop the indexes no query needs",
	},
	{
		`SELECT c.relname, ic.relname, i.indnkeyatts FROM pg_index i
		 JOIN pg_class c ON c.oid = i.indrelid
		 JOIN pg_class ic ON ic.oid = i.indexrelid
		 WHERE c.relnamespace = current_schema()::regnamespace AND i.indnkeyatts > 5
		 ORDER BY c.relname, ic.relname`,
		"index %s.%s covers %s columns; an index covers at most 5: keep the leading columns queries filter on",
	},
	{
		`SELECT c.relname, k.conname FROM pg_constraint k JOIN pg_class c ON c.oid = k.conrelid
		 WHERE k.connamespace = current_schema()::regnamespace AND k.contype = 'f'
		 ORDER BY c.relname, k.conname`,
		"table %s declares foreign key %s; tables refer to each other by ID alone, with the reference kept by the domain: drop the constraint",
	},
	{
		`SELECT g.tgname, c.relname FROM pg_trigger g JOIN pg_class c ON c.oid = g.tgrelid
		 WHERE c.relnamespace = current_schema()::regnamespace AND NOT g.tgisinternal
		 ORDER BY g.tgname`,
		"trigger %s on %s; the schema holds tables and indexes, and behaviour lives in the service: drop the trigger and move its logic to a use case",
	},
	{
		`SELECT relname FROM pg_class
		 WHERE relnamespace = current_schema()::regnamespace AND relkind IN ('v', 'm') ORDER BY relname`,
		"view %s; the schema holds tables and indexes, and reads live in query repositories: drop the view and move its query there",
	},
	{
		`SELECT CASE prokind WHEN 'p' THEN 'PROCEDURE' ELSE 'FUNCTION' END, proname FROM pg_proc
		 WHERE pronamespace = current_schema()::regnamespace ORDER BY proname`,
		"%s %s; the schema holds tables and indexes, and behaviour lives in the service: drop it and move its logic to Go",
	},
}

// tables describes every table of db's schema, comments included.
func tables(t *testing.T, db *pgxpool.Pool) map[string]string {
	t.Helper()
	described := map[string]string{}
	for _, row := range queryRows(t, db, "SELECT tablename FROM pg_tables WHERE schemaname = current_schema()") {
		described[row[0]] = describe(t, db, row[0], append(slices.Clone(structure), comments...))
	}
	return described
}

func sortedKeys(maps ...map[string]string) []string {
	var keys []string
	for _, m := range maps {
		for key := range m {
			if !slices.Contains(keys, key) {
				keys = append(keys, key)
			}
		}
	}
	slices.Sort(keys)
	return keys
}

func lineDiff(want, got string) string {
	wantLines, gotLines := strings.Split(want, "\n"), strings.Split(got, "\n")
	var diff strings.Builder
	for _, line := range wantLines {
		if line != "" && !slices.Contains(gotLines, line) {
			diff.WriteString("- " + line + "\n")
		}
	}
	for _, line := range gotLines {
		if line != "" && !slices.Contains(wantLines, line) {
			diff.WriteString("+ " + line + "\n")
		}
	}
	if diff.Len() == 0 {
		return "the same lines in a different order\n"
	}
	return diff.String()
}
