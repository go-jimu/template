//go:build integration

package mysqltest

import (
	"database/sql"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var autoIncrement = regexp.MustCompile(` AUTO_INCREMENT=\d+`)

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
		if _, err := replayed.Exec(patch.SQL); err != nil {
			return []string{fmt.Sprintf("patches/%s fails on the merge-base schema: %v; correct its added statements so they run after the earlier ones", patch.Name, err)}
		}
	}
	current, err := s.Database(t, change.Current)
	if err != nil {
		return []string{fmt.Sprintf("schema.sql fails on an empty database: %v; correct the statement", err)}
	}
	want, got := createStatements(t, replayed), createStatements(t, current)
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

// Violations builds script in a fresh database and describes every physical property information_schema reports outside the conventions.
func (s *Server) Violations(t *testing.T, script string) []string {
	t.Helper()
	db, err := s.Database(t, script)
	if err != nil {
		return []string{fmt.Sprintf("the schema fails on an empty database: %v; correct the statement", err)}
	}
	var violations []string
	for _, check := range physicalChecks {
		rows := query(t, db, check.query)
		for _, row := range rows {
			violations = append(violations, fmt.Sprintf(check.format, row...))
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
		`SELECT table_name, engine FROM information_schema.tables
		 WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE' AND engine <> 'InnoDB'`,
		"table %s uses engine %s; tables use InnoDB: declare ENGINE=InnoDB",
	},
	{
		`SELECT table_name, table_collation FROM information_schema.tables
		 WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE'
		 AND table_collation NOT IN ('utf8mb4_unicode_ci', 'utf8mb4_0900_bin')`,
		"table %s uses collation %s; business tables use utf8mb4_unicode_ci and store tables utf8mb4_0900_bin: declare DEFAULT CHARSET=utf8mb4 and one of them",
	},
	{
		`SELECT c.table_name, c.column_name, c.collation_name FROM information_schema.columns c
		 JOIN information_schema.tables t ON t.table_schema = c.table_schema AND t.table_name = c.table_name
		 WHERE c.table_schema = DATABASE() AND t.table_type = 'BASE TABLE' AND c.collation_name IS NOT NULL
		 AND c.collation_name NOT IN ('utf8mb4_unicode_ci', 'utf8mb4_0900_bin')`,
		"column %s.%s uses collation %s; text columns take the table's utf8mb4 collation: drop the column's CHARACTER SET and COLLATE",
	},
	{
		`SELECT c.table_name, c.column_name, c.data_type FROM information_schema.columns c
		 JOIN information_schema.tables t ON t.table_schema = c.table_schema AND t.table_name = c.table_name
		 WHERE c.table_schema = DATABASE() AND t.table_type = 'BASE TABLE'
		 AND c.data_type IN ('float', 'double', 'enum', 'set', 'timestamp', 'datetime')`,
		"column %s.%s is %s; columns hold DECIMAL or integers for numbers, a TINYINT code or VARCHAR for a choice, and BIGINT Unix time or DATE for time: change its type",
	},
	{
		`SELECT table_name, COUNT(DISTINCT index_name) AS n FROM information_schema.statistics
		 WHERE table_schema = DATABASE() GROUP BY table_name HAVING n > 16`,
		"table %s has %s indexes; a table keeps at most 16: drop the indexes no query needs",
	},
	{
		`SELECT table_name, index_name, COUNT(*) AS n FROM information_schema.statistics
		 WHERE table_schema = DATABASE() GROUP BY table_name, index_name HAVING n > 5`,
		"index %s.%s covers %s columns; an index covers at most 5: keep the leading columns queries filter on",
	},
	{
		`SELECT table_name, constraint_name FROM information_schema.referential_constraints
		 WHERE constraint_schema = DATABASE()`,
		"table %s declares foreign key %s; tables refer to each other by ID alone, with the reference kept by the domain: drop the constraint",
	},
	{
		`SELECT trigger_name, event_object_table FROM information_schema.triggers WHERE trigger_schema = DATABASE()`,
		"trigger %s on %s; the schema holds tables and indexes, and behaviour lives in the service: drop the trigger and move its logic to a use case",
	},
	{
		`SELECT table_name FROM information_schema.views WHERE table_schema = DATABASE()`,
		"view %s; the schema holds tables and indexes, and reads live in query repositories: drop the view and move its query there",
	},
	{
		`SELECT routine_type, routine_name FROM information_schema.routines WHERE routine_schema = DATABASE()`,
		"%s %s; the schema holds tables and indexes, and behaviour lives in the service: drop it and move its logic to Go",
	},
	{
		`SELECT event_name FROM information_schema.events WHERE event_schema = DATABASE()`,
		"event %s; the schema holds tables and indexes, and scheduled work runs in the service: drop the event and schedule a task",
	},
}

func createStatements(t *testing.T, db *sql.DB) map[string]string {
	t.Helper()
	statements := map[string]string{}
	for _, row := range query(t, db, "SELECT table_name FROM information_schema.tables WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE'") {
		table := fmt.Sprint(row[0])
		var name, statement string
		if err := db.QueryRow(fmt.Sprintf("SHOW CREATE TABLE `%s`", table)).Scan(&name, &statement); err != nil {
			t.Fatal(err)
		}
		statements[table] = autoIncrement.ReplaceAllString(statement, "")
	}
	return statements
}

func query(t *testing.T, db *sql.DB, statement string, args ...any) [][]any {
	t.Helper()
	rows, err := db.Query(statement, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	columns, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	var result [][]any
	for rows.Next() {
		values := make([]sql.RawBytes, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			t.Fatal(err)
		}
		row := make([]any, len(values))
		for i, v := range values {
			row[i] = string(v)
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return result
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
