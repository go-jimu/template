//go:build integration

package mysqltest

import (
	"fmt"
	"strings"
	"testing"

	"xorm.io/xorm"
)

// DescribeTable lists table's collation, columns and indexes, one per line, without the table's name or comments.
func DescribeTable(t *testing.T, engine *xorm.Engine, table string) string {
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
