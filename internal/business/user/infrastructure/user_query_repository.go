package infrastructure

import (
	"context"
	"strings"

	jimuxorm "github.com/go-jimu/contrib/transaction/xorm"
	"github.com/go-jimu/template/internal/business/user/application/query"
	"github.com/go-jimu/template/internal/business/user/domain"
	"github.com/samber/oops"
)

type userQueryRepository struct {
	db *jimuxorm.DB
}

var _ query.Repository = (*userQueryRepository)(nil)

// NewUserQueryRepository creates the MySQL query.Repository, whose reads join the caller's transaction when there is one.
func NewUserQueryRepository(db *jimuxorm.DB) query.Repository {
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
	found, err := session.
		Cols("id", "name", "email").
		Where("id = ? AND deleted_at = 0", userID).
		Get(data)
	if err != nil {
		return query.User{}, errs.Wrap(err)
	}
	if !found {
		return query.User{}, errs.Wrap(domain.ErrUserNotFound)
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
	session = session.
		Cols("id", "name", "email").
		Where("deleted_at = 0")
	if filter.NamePrefix != "" {
		session = session.Where("name LIKE ? ESCAPE '!'", escapeLike(filter.NamePrefix)+"%")
	}
	if filter.After != "" {
		session = session.Where("id < ?", filter.After)
	}
	rows := make([]userDO, 0, filter.Limit+1)
	if err = session.Desc("id").Limit(filter.Limit + 1).Find(&rows); err != nil {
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
