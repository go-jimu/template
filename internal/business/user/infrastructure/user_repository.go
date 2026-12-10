// Package infrastructure implements the User context's ports on PostgreSQL
// through pgx. Data Objects are separate types, converted explicitly in
// convert.go.
package infrastructure

import (
	"context"
	"database/sql"
	"errors"
	"time"

	jimupgx "github.com/go-jimu/contrib/transaction/pgx"
	"github.com/go-jimu/template/internal/business/user/domain"
	"github.com/jackc/pgx/v5"
	"github.com/samber/oops"
)

type userRepository struct {
	db *jimupgx.DB
}

var _ domain.Repository = (*userRepository)(nil)

// NewUserRepository creates the PostgreSQL domain.Repository, whose statements join the use case's transaction.
func NewUserRepository(db *jimupgx.DB) domain.Repository {
	return &userRepository{db: db}
}

// Get loads one non-deleted User Aggregate.
func (r *userRepository) Get(ctx context.Context, userID string) (*domain.User, error) {
	errs := oops.With("user_id", userID)
	session, err := r.db.Session(ctx)
	if err != nil {
		return nil, errs.Wrap(err)
	}
	rows, err := session.Query(ctx,
		`SELECT id, name, password, email, version, created_at, updated_at, deleted_at
		 FROM user_account WHERE id = $1 AND deleted_at IS NULL`,
		userID,
	)
	if err != nil {
		return nil, errs.Wrap(err)
	}
	data, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByName[userDO])
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errs.Wrap(domain.ErrUserNotFound)
	}
	if err != nil {
		return nil, errs.Wrap(err)
	}
	return userFromDO(data)
}

// Save inserts a new User at version 1, or updates one whose version still
// matches and increments it.
func (r *userRepository) Save(ctx context.Context, user *domain.User) error {
	if user == nil {
		return oops.New("save user: nil aggregate")
	}
	errs := oops.With("user_id", user.ID, "version", user.Version)
	session, err := r.db.Session(ctx)
	if err != nil {
		return errs.Wrap(err)
	}
	data := userToDO(user)
	now := time.Now().UTC()

	if user.Version == 0 {
		data.Version = 1
		data.CreatedAt = now
		data.UpdatedAt = now
		inserted, err := session.Exec(ctx,
			`INSERT INTO user_account (id, name, password, email, version, created_at, updated_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			data.ID, data.Name, data.Password, data.Email, data.Version, data.CreatedAt, data.UpdatedAt,
		)
		if err != nil {
			return errs.Wrap(err)
		}
		if inserted.RowsAffected() != 1 {
			return errs.Wrap(sql.ErrNoRows)
		}
		return nil
	}

	data.UpdatedAt = now
	updated, err := session.Exec(ctx,
		`UPDATE user_account
		 SET name = $1, password = $2, email = $3, updated_at = $4, version = version + 1
		 WHERE id = $5 AND version = $6 AND deleted_at IS NULL`,
		data.Name, data.Password, data.Email, data.UpdatedAt, user.ID, user.Version,
	)
	if err != nil {
		return errs.Wrap(err)
	}
	if updated.RowsAffected() != 1 {
		return errs.Wrap(domain.ErrConcurrentModification)
	}
	return nil
}
