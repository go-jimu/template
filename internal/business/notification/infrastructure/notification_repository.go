// Package infrastructure implements the Notification ports: the MySQL
// Repository, which converts Data Objects explicitly and locks optimistically
// on version, and the stand-in welcome delivery.
package infrastructure

import (
	"context"
	"database/sql"
	"errors"
	"time"

	jimumysql "github.com/go-jimu/contrib/transaction/mysql"
	"github.com/go-jimu/template/internal/business/notification/domain"
	"github.com/go-jimu/template/internal/pkg/runtime/database"
	"github.com/samber/oops"
)

type notificationRepository struct {
	db *jimumysql.DB
}

var _ domain.Repository = (*notificationRepository)(nil)

// NewNotificationRepository creates the MySQL domain.Repository, which joins
// the caller's transaction when there is one.
func NewNotificationRepository(db *jimumysql.DB) domain.Repository {
	return &notificationRepository{db: db}
}

// Get implements domain.Repository.
func (r *notificationRepository) Get(ctx context.Context, id string) (*domain.WelcomeNotification, error) {
	errs := oops.With("notification_id", id)
	session, err := r.db.Session(ctx)
	if err != nil {
		return nil, errs.Wrap(err)
	}
	data := new(welcomeNotificationDO)
	err = session.QueryRowContext(
		ctx,
		"SELECT "+welcomeNotificationColumns+" FROM welcome_notification WHERE id = ?",
		id,
	).Scan(data.fields()...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errs.Wrap(domain.ErrNotificationNotFound)
	}
	if err != nil {
		return nil, errs.Wrap(err)
	}
	return notificationFromDO(data)
}

// Save implements domain.Repository, inserting at version 1 and incrementing
// the version on update.
func (r *notificationRepository) Save(ctx context.Context, notification *domain.WelcomeNotification) error {
	if notification == nil {
		return oops.New("save welcome notification: nil aggregate")
	}
	errs := oops.With("notification_id", notification.ID, "version", notification.Version)
	session, err := r.db.Session(ctx)
	if err != nil {
		return errs.Wrap(err)
	}
	data := notificationToDO(notification)
	now := database.NewTimestamp(time.Now().UTC())

	if notification.Version == 0 {
		data.Version = 1
		data.CreatedAt = now
		data.UpdatedAt = now
		result, err := session.ExecContext(
			ctx,
			"INSERT INTO welcome_notification ("+welcomeNotificationColumns+") VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
			data.ID, data.RecipientAddress, data.RecipientName, data.Reference,
			data.Status, data.Version, data.CreatedAt, data.UpdatedAt,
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

	data.UpdatedAt = now
	result, err := session.ExecContext(
		ctx,
		`UPDATE welcome_notification
		 SET status = ?, updated_at = ?, version = version + 1
		 WHERE id = ? AND version = ?`,
		data.Status, data.UpdatedAt, notification.ID, notification.Version,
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
