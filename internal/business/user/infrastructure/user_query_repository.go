package infrastructure

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	jimumysql "github.com/go-jimu/contrib/transaction/mysql"
	"github.com/go-jimu/template/internal/business/user/application/query"
	"github.com/go-jimu/template/internal/business/user/domain"
	"github.com/huandu/go-sqlbuilder"
	"github.com/samber/oops"
)

type userQueryRepository struct {
	db *jimumysql.DB
}

var _ query.Repository = (*userQueryRepository)(nil)

// NewUserQueryRepository creates the MySQL query.Repository, whose reads join the caller's transaction when there is one.
func NewUserQueryRepository(db *jimumysql.DB) query.Repository {
	return &userQueryRepository{db: db}
}

// Get returns one non-deleted User read model.
func (r *userQueryRepository) Get(ctx context.Context, userID string) (query.User, error) {
	errs := oops.With("user_id", userID)
	session, err := r.db.Session(ctx)
	if err != nil {
		return query.User{}, errs.Wrap(err)
	}
	data := new(userDO)
	err = session.QueryRowContext(
		ctx,
		"SELECT id, name, email FROM user_account WHERE id = ? AND deleted_at = 0",
		userID,
	).Scan(&data.ID, &data.Name, &data.Email)
	if errors.Is(err, sql.ErrNoRows) {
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
	sb := sqlbuilder.MySQL.NewSelectBuilder()
	sb.Select("id", "name", "email").
		From("user_account").
		Where("deleted_at = 0")
	if filter.NamePrefix != "" {
		sb.Where(sb.Like("name", escapeLike(filter.NamePrefix)+"%") + " ESCAPE '!'")
	}
	if filter.After != "" {
		sb.Where(sb.LessThan("id", filter.After))
	}
	sb.OrderByDesc("id").Limit(filter.Limit + 1)
	statement, args := sb.Build()
	found, err := session.QueryContext(ctx, statement, args...)
	if err != nil {
		return query.UserPage{}, errs.Wrap(err)
	}
	defer func() { _ = found.Close() }()

	rows := make([]userDO, 0, filter.Limit+1)
	for found.Next() {
		var row userDO
		if err = found.Scan(&row.ID, &row.Name, &row.Email); err != nil {
			return query.UserPage{}, errs.Wrap(err)
		}
		rows = append(rows, row)
	}
	if err = found.Err(); err != nil {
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

// likeEscaper escapes LIKE wildcards with '!', which works whatever the
// server's NO_BACKSLASH_ESCAPES mode.
var likeEscaper = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

// escapeLike returns s as a literal LIKE pattern.
func escapeLike(s string) string {
	return likeEscaper.Replace(s)
}
