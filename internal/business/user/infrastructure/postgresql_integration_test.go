//go:build integration

package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	jimupgx "github.com/go-jimu/contrib/transaction/pgx"
	"github.com/go-jimu/template/internal/business/user/application/query"
	"github.com/go-jimu/template/internal/business/user/domain"
	"github.com/go-jimu/template/internal/pkg/runtime/database/postgrestest"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// newPostgreSQLPool starts PostgreSQL with the schema loaded.
func newPostgreSQLPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return postgrestest.NewPool(t)
}

func TestPostgreSQL(t *testing.T) {
	pool := newPostgreSQLPool(t)
	db, err := jimupgx.New(pool)
	if err != nil {
		t.Fatal(err)
	}
	repository := NewUserRepository(db)
	queries := NewUserQueryRepository(db)

	t.Run("repository round-trips and locks optimistically", func(t *testing.T) {
		ctx := context.Background()
		user, err := domain.NewUser("Round Trip", "current-pass", "round@example.com")
		if err != nil {
			t.Fatal(err)
		}
		if err = repository.Save(ctx, user); err != nil {
			t.Fatal(err)
		}
		loaded, err := repository.Get(ctx, user.ID)
		if err != nil {
			t.Fatal(err)
		}
		if loaded.Version != 1 || loaded.Email != user.Email {
			t.Fatalf("loaded User = %+v", loaded)
		}
		stale, err := repository.Get(ctx, user.ID)
		if err != nil {
			t.Fatal(err)
		}

		if err = loaded.ChangePassword("current-pass", "next-pass-1"); err != nil {
			t.Fatal(err)
		}
		if err = repository.Save(ctx, loaded); err != nil {
			t.Fatal(err)
		}
		updated, err := repository.Get(ctx, user.ID)
		if err != nil {
			t.Fatal(err)
		}
		if updated.Version != 2 {
			t.Fatalf("Version after one update = %d, want 2", updated.Version)
		}
		if err = stale.ChangePassword("current-pass", "next-pass-2"); err != nil {
			t.Fatal(err)
		}
		if err = repository.Save(ctx, stale); !errors.Is(err, domain.ErrConcurrentModification) {
			t.Fatalf("stale Save() error = %v, want %v", err, domain.ErrConcurrentModification)
		}
		if _, err = repository.Get(ctx, "0197e113-98c8-7c96-a6cd-1d1fc868825a"); !errors.Is(err, domain.ErrUserNotFound) {
			t.Fatalf("Get(missing) error = %v, want %v", err, domain.ErrUserNotFound)
		}
	})

	t.Run("query lists keyset pages newest first", func(t *testing.T) {
		ctx := context.Background()
		created := make([]string, 0, 5)
		for index := range 5 {
			user, err := domain.NewUser(fmt.Sprintf("Page %d", index), "current-pass", fmt.Sprintf("page%d@example.com", index))
			if err != nil {
				t.Fatal(err)
			}
			if err = repository.Save(ctx, user); err != nil {
				t.Fatal(err)
			}
			created = append(created, user.ID)
		}

		var listed []string
		filter := query.ListFilter{NamePrefix: "Page", Limit: 2}
		for {
			page, err := queries.List(ctx, filter)
			if err != nil {
				t.Fatal(err)
			}
			for _, user := range page.Users {
				listed = append(listed, user.ID)
			}
			if page.NextCursor == "" {
				break
			}
			filter.After = page.NextCursor
		}
		if len(listed) != len(created) {
			t.Fatalf("listed %d Users, want %d", len(listed), len(created))
		}
		for index := range created {
			if listed[index] != created[len(created)-1-index] {
				t.Fatalf("listed %v, want newest first of %v", listed, created)
			}
		}

		got, err := queries.Get(ctx, created[0])
		if err != nil || got.Name != "Page 0" {
			t.Fatalf("Get() = %+v, %v", got, err)
		}
	})

	t.Run("name prefix matches wildcards literally", func(t *testing.T) {
		ctx := context.Background()
		for index, name := range []string{"100% Juice", "100 Juice", "a_b", "axb", "c!d"} {
			user, err := domain.NewUser(name, "current-pass", fmt.Sprintf("wildcard%d@example.com", index))
			if err != nil {
				t.Fatal(err)
			}
			if err = repository.Save(ctx, user); err != nil {
				t.Fatal(err)
			}
		}
		for prefix, want := range map[string]string{"100%": "100% Juice", "a_": "a_b", "c!": "c!d"} {
			page, err := queries.List(ctx, query.ListFilter{NamePrefix: prefix, Limit: 10})
			if err != nil {
				t.Fatal(err)
			}
			if len(page.Users) != 1 || page.Users[0].Name != want {
				t.Fatalf("List(prefix %q) = %+v, want only %q", prefix, page.Users, want)
			}
		}
	})

	t.Run("name prefix compares case-sensitively", func(t *testing.T) {
		page, err := queries.List(context.Background(), query.ListFilter{NamePrefix: "page", Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Users) != 0 {
			t.Fatalf("List(prefix %q) = %+v, want none of the Users named Page", "page", page.Users)
		}
	})

	t.Run("list queries read the active Users' indexes in order", func(t *testing.T) {
		ctx := context.Background()
		conn, err := pool.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Release()
		if _, err = conn.Exec(ctx, "SET enable_seqscan = off"); err != nil {
			t.Fatal(err)
		}
		for statement, index := range map[string]string{
			"SELECT id, name, email FROM user_account " +
				"WHERE deleted_at IS NULL AND id < 'ffffffff-ffff-7fff-bfff-ffffffffffff' ORDER BY id DESC LIMIT 21": "user_account_active_idx",
			"SELECT id, name, email FROM user_account " +
				"WHERE deleted_at IS NULL AND name LIKE 'Page%' ESCAPE '!' ORDER BY id DESC LIMIT 21": "user_account_active_",
		} {
			rows, err := conn.Query(ctx, "EXPLAIN "+statement)
			if err != nil {
				t.Fatal(err)
			}
			lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil {
				t.Fatal(err)
			}
			plan := strings.Join(lines, "\n")
			if !strings.Contains(plan, index) {
				t.Fatalf("EXPLAIN %s =\n%s\nwant a scan of %s", statement, plan, index)
			}
		}
	})
}
