// Package infrastructure implements the User context's ports on MySQL through
// database/sql. Data Objects are separate types, converted explicitly in
// convert.go.
package infrastructure

import (
	"context"
	"database/sql"
	"errors"
	"time"

	jimumysql "github.com/go-jimu/contrib/transaction/mysql"
	"github.com/go-jimu/template/internal/business/user/domain"
	"github.com/go-jimu/template/internal/pkg/runtime/database"
	"github.com/samber/oops"
)

type userRepository struct {
	db *jimumysql.DB
}

var _ domain.Repository = (*userRepository)(nil)

// NewUserRepository creates the MySQL domain.Repository, whose statements join the use case's transaction.
func NewUserRepository(db *jimumysql.DB) domain.Repository {
	return &userRepository{db: db}
}

// Get loads one non-deleted User Aggregate.
func (r *userRepository) Get(ctx context.Context, userID string) (*domain.User, error) {
	errs := oops.With("user_id", userID)
	session, err := r.db.Session(ctx)
	if err != nil {
		return nil, errs.Wrap(err)
	}
	data := new(userDO)
	err = session.QueryRowContext(
		ctx,
		"SELECT "+userColumns+" FROM user_account WHERE id = ? AND deleted_at = 0",
		userID,
	).Scan(data.fields()...)
	if errors.Is(err, sql.ErrNoRows) {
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
		data.CreatedAt = database.NewTimestamp(now)
		data.UpdatedAt = database.NewTimestamp(now)
		data.DeletedAt = database.NewTimestamp(database.UnixEpoch)
		result, err := session.ExecContext(
			ctx,
			"INSERT INTO user_account ("+userColumns+") VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
			data.ID, data.Name, data.Password, data.Email,
			data.Version, data.CreatedAt, data.UpdatedAt, data.DeletedAt,
		)
		if err != nil {
			return errs.Wrap(err)
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return errs.Wrap(err)
		}
		if affected != 1 {
			return errs.Wrap(sql.ErrNoRows)
		}
		return nil
	}

	data.UpdatedAt = database.NewTimestamp(now)
	result, err := session.ExecContext(
		ctx,
		`UPDATE user_account
		 SET name = ?, password = ?, email = ?, updated_at = ?, version = version + 1
		 WHERE id = ? AND version = ? AND deleted_at = 0`,
		data.Name, data.Password, data.Email, data.UpdatedAt, user.ID, user.Version,
	)
	if err != nil {
		return errs.Wrap(err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return errs.Wrap(err)
	}
	if affected != 1 {
		return errs.Wrap(domain.ErrConcurrentModification)
	}
	return nil
}
