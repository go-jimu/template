//go:build integration

package postgrestest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// ErrNoMergeBase means git found no merge-base, so there is no earlier schema to replay patches onto.
var ErrNoMergeBase = errors.New("no merge-base")

// Change is how a database directory's schema changed since the merge-base.
type Change struct {
	// Base is schema.sql at the merge-base, empty when it did not exist yet.
	Base string
	// Patches is the patch text added since, new files whole and appended tails of existing ones, by file name.
	Patches []Patch
	// Current is schema.sql in the working tree.
	Current string
}

// Patch is the text one patch file gained since the merge-base.
type Patch struct {
	Name string
	SQL  string
}

// ChangeSince reads the Change of dir, a migrations/<db> directory, since the merge-base of HEAD and base.
func ChangeSince(ctx context.Context, dir, base string) (Change, error) {
	mergeBase, err := git(ctx, dir, "merge-base", "HEAD", base)
	if err != nil {
		return Change{}, fmt.Errorf("%w with %s: %w", ErrNoMergeBase, base, err)
	}
	mergeBase = strings.TrimSpace(mergeBase)
	current, err := os.ReadFile(filepath.Join(dir, "schema.sql"))
	if err != nil {
		return Change{}, err
	}
	change := Change{Current: string(current)}
	if change.Base, err = showIfExists(ctx, dir, mergeBase, "schema.sql"); err != nil {
		return Change{}, err
	}
	listed, err := git(ctx, dir, "ls-tree", "--name-only", mergeBase, "--", "patches/")
	if err != nil {
		return Change{}, err
	}
	now, err := patchNames(dir)
	if err != nil {
		return Change{}, err
	}
	for name := range strings.Lines(listed) {
		name = strings.TrimSuffix(name, "\n")
		if strings.HasSuffix(name, ".sql") && !slices.Contains(now, path.Base(name)) {
			return Change{}, fmt.Errorf("%s exists at the merge-base but not in the working tree; patches only grow, so restore it and add the change as a new patch", name)
		}
	}
	for _, name := range now {
		patch, err := addedSince(ctx, dir, mergeBase, name)
		if err != nil {
			return Change{}, err
		}
		change.Patches = append(change.Patches, patch)
	}
	return change, nil
}

func addedSince(ctx context.Context, dir, mergeBase, name string) (Patch, error) {
	current, err := os.ReadFile(filepath.Join(dir, "patches", name))
	if err != nil {
		return Patch{}, err
	}
	before, err := showIfExists(ctx, dir, mergeBase, "patches/"+name)
	if err != nil {
		return Patch{}, err
	}
	tail, ok := bytes.CutPrefix(current, []byte(before))
	if !ok {
		return Patch{}, fmt.Errorf("patches/%s changes text the merge-base already has; patches only append, so restore that text and append the change at the end or in a new patch", name)
	}
	return Patch{Name: name, SQL: string(tail)}, nil
}

func patchNames(dir string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(dir, "patches"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

func showIfExists(ctx context.Context, dir, rev, name string) (string, error) {
	if _, err := git(ctx, dir, "cat-file", "-e", rev+":./"+name); err != nil {
		return "", nil
	}
	return git(ctx, dir, "show", rev+":./"+name)
}

func git(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}

func hasStatements(script string) bool {
	for line := range strings.Lines(script) {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "--") && !strings.HasPrefix(line, "#") {
			return true
		}
	}
	return false
}
