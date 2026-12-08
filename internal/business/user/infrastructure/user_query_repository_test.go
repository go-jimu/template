package infrastructure

import "testing"

// Intent: a name prefix is a literal: LIKE's wildcards and the escape
// character match only themselves.
func TestEscapeLike(t *testing.T) {
	for in, want := range map[string]string{
		"Alice": "Alice",
		"100%":  "100!%",
		"a_b":   "a!_b",
		"c!d":   "c!!d",
		`e\f`:   `e\f`,
	} {
		if got := escapeLike(in); got != want {
			t.Errorf("escapeLike(%q) = %q, want %q", in, got, want)
		}
	}
}
