package internal

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// xormColumnTag is the one xorm struct tag shape allowed: a quoted column
// name, optionally the primary key, or "-" for a field xorm skips.
var xormColumnTag = regexp.MustCompile(`^(-|'[a-z][a-z0-9_]*'( pk)?)$`)

// Intent: xorm only maps fields to columns. An unquoted tag word that xorm
// knows as a keyword, such as version, created, updated, or deleted, turns
// on an implicit feature: an unquoted `version` once made every update add
// xorm's own version increment to the repository's, so a stored version grew
// by 2. Repositories write such columns explicitly instead.
func TestXormTagsNameColumnsOnly(t *testing.T) {
	files := token.NewFileSet()
	for _, root := range []string{".", "../cmd"} {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") {
				return walkErr
			}
			file, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			ast.Inspect(file, func(node ast.Node) bool {
				field, ok := node.(*ast.Field)
				if !ok || field.Tag == nil {
					return true
				}
				tag, err := strconv.Unquote(field.Tag.Value)
				if err != nil {
					t.Errorf("%s: unreadable struct tag %s", files.Position(field.Pos()), field.Tag.Value)
					return true
				}
				if value, ok := reflect.StructTag(tag).Lookup("xorm"); ok && !xormColumnTag.MatchString(value) {
					t.Errorf("%s: xorm tag %q must be a quoted column name, optionally with pk",
						files.Position(field.Pos()), value)
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestXormColumnTagShape(t *testing.T) {
	for tag, want := range map[string]bool{
		"'id' pk":              true,
		"'created_at'":         true,
		"-":                    true,
		"version":              false,
		"id pk":                false,
		"'version' version":    false,
		"'created_at' created": false,
	} {
		if got := xormColumnTag.MatchString(tag); got != want {
			t.Errorf("xormColumnTag.MatchString(%q) = %v, want %v", tag, got, want)
		}
	}
}
