// Package infrastructure implements the Notification ports: the PostgreSQL
// Repository, which converts Data Objects explicitly and locks optimistically
// on version, and the stand-in welcome delivery.
package infrastructure

import (
	"context"
	"database/sql"
	"errors"
	"time"

	jimupgx "github.com/go-jimu/contrib/transaction/pgx"
	"github.com/go-jimu/template/internal/business/notification/domain"
	"github.com/jackc/pgx/v5"
	"github.com/samber/oops"
)

type notificationRepository struct {
	db *jimupgx.DB
}

var _ domain.Repository = (*notificationRepository)(nil)

// NewNotificationRepository creates the PostgreSQL domain.Repository, which
// joins the caller's transaction when there is one.
func NewNotificationRepository(db *jimupgx.DB) domain.Repository {
	return &notificationRepository{db: db}
}

// Get implements domain.Repository.
func (r *notificationRepository) Get(ctx context.Context, id string) (*domain.WelcomeNotification, error) {
	errs := oops.With("notification_id", id)
	session, err := r.db.Session(ctx)
	if err != nil {
		return nil, errs.Wrap(err)
	}
	rows, err := session.Query(ctx,
		`SELECT id, recipient_address, recipient_name, reference, status, version, created_at, updated_at
		 FROM welcome_notification WHERE id = $1`,
		id,
	)
	if err != nil {
		return nil, errs.Wrap(err)
	}
	data, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByName[welcomeNotificationDO])
	if errors.Is(err, pgx.ErrNoRows) {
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
	now := time.Now().UTC()

	if notification.Version == 0 {
		data.Version = 1
		data.CreatedAt = now
		data.UpdatedAt = now
		inserted, err := session.Exec(ctx,
			`INSERT INTO welcome_notification
			   (id, recipient_address, recipient_name, reference, status, version, created_at, updated_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			data.ID, data.RecipientAddress, data.RecipientName, data.Reference,
			data.Status, data.Version, data.CreatedAt, data.UpdatedAt,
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
		`UPDATE welcome_notification
		 SET status = $1, updated_at = $2, version = version + 1
		 WHERE id = $3 AND version = $4`,
		data.Status, data.UpdatedAt, notification.ID, notification.Version,
	)
	if err != nil {
		return errs.Wrap(err)
	}
	if updated.RowsAffected() != 1 {
		return errs.Wrap(domain.ErrConcurrentModification)
	}
	return nil
}
