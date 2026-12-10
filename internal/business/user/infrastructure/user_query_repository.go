package infrastructure

import (
	"context"
	"errors"
	"strings"

	jimupgx "github.com/go-jimu/contrib/transaction/pgx"
	"github.com/go-jimu/template/internal/business/user/application/query"
	"github.com/go-jimu/template/internal/business/user/domain"
	"github.com/jackc/pgx/v5"
	"github.com/samber/oops"
)

type userQueryRepository struct {
	db *jimupgx.DB
}

var _ query.Repository = (*userQueryRepository)(nil)

// NewUserQueryRepository creates the PostgreSQL query.Repository, whose reads join the caller's transaction when there is one.
func NewUserQueryRepository(db *jimupgx.DB) query.Repository {
	return &userQueryRepository{db: db}
}

// Get returns one non-deleted User read model.
func (r *userQueryRepository) Get(ctx context.Context, userID string) (query.User, error) {
	errs := oops.With("user_id", userID)
	session, err := r.db.Session(ctx)
	if err != nil {
		return query.User{}, errs.Wrap(err)
	}
	rows, err := session.Query(ctx,
		`SELECT id, name, email FROM user_account WHERE id = $1 AND deleted_at IS NULL`,
		userID,
	)
	if err != nil {
		return query.User{}, errs.Wrap(err)
	}
	data, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[userDO])
	if errors.Is(err, pgx.ErrNoRows) {
		return query.User{}, errs.Wrap(domain.ErrUserNotFound)
	}
	if err != nil {
		return query.User{}, errs.Wrap(err)
	}
	return userReadModelFromDO(data), nil
}

// List returns one keyset page of non-deleted User read models, newest first.
func (r *userQueryRepository) List(ctx context.Context, filter query.ListFilter) (query.UserPage, error) {
	errs := oops.With("after", filter.After, "limit", filter.Limit)
	session, err := r.db.Session(ctx)
	if err != nil {
		return query.UserPage{}, errs.Wrap(err)
	}
	var statement strings.Builder
	statement.WriteString(`SELECT id, name, email FROM user_account WHERE deleted_at IS NULL`)
	args := pgx.NamedArgs{"limit": filter.Limit + 1}
	if filter.NamePrefix != "" {
		statement.WriteString(` AND name LIKE @prefix ESCAPE '!'`)
		args["prefix"] = escapeLike(filter.NamePrefix) + "%"
	}
	if filter.After != "" {
		statement.WriteString(` AND id < @after`)
		args["after"] = filter.After
	}
	statement.WriteString(` ORDER BY id DESC LIMIT @limit`)
	found, err := session.Query(ctx, statement.String(), args)
	if err != nil {
		return query.UserPage{}, errs.Wrap(err)
	}
	rows, err := pgx.CollectRows(found, pgx.RowToStructByNameLax[userDO])
	if err != nil {
		return query.UserPage{}, errs.Wrap(err)
	}

	page := query.UserPage{}
	if len(rows) > filter.Limit {
		rows = rows[:filter.Limit]
		page.NextCursor = rows[len(rows)-1].ID
	}
	page.Users = make([]query.User, len(rows))
	for index := range rows {
		page.Users[index] = userReadModelFromDO(&rows[index])
	}
	return page, nil
}

// likeEscaper escapes LIKE wildcards with '!', which the statement names in
// its ESCAPE clause.
var likeEscaper = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

// escapeLike returns s as a literal LIKE pattern.
func escapeLike(s string) string {
	return likeEscaper.Replace(s)
}
