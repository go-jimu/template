// Package infrastructure implements the Notification ports: the MySQL
// Repository, which converts Data Objects explicitly and locks optimistically
// on version, and the stand-in welcome delivery.
package infrastructure

import (
	"context"
	"database/sql"
	"errors"
	"time"

	jimuxorm "github.com/go-jimu/contrib/transaction/xorm"
	"github.com/go-jimu/template/internal/business/notification/domain"
	"github.com/go-jimu/template/internal/pkg/database"
	"github.com/samber/oops"
)

type notificationRepository struct {
	db *jimuxorm.DB
}

var _ domain.Repository = (*notificationRepository)(nil)

// NewNotificationRepository creates the MySQL domain.Repository, which joins
// the caller's transaction when there is one.
func NewNotificationRepository(db *jimuxorm.DB) domain.Repository {
	return &notificationRepository{db: db}
}

// Get implements domain.Repository.
func (r *notificationRepository) Get(ctx context.Context, id string) (*domain.WelcomeNotification, error) {
	session, err := r.db.Session(ctx)
	if err != nil {
		return nil, oops.With("operation", "notification.get").With("notification_id", id).Wrap(err)
	}
	data := new(welcomeNotificationDO)
	found, err := session.
		Cols("id", "recipient_address", "recipient_name", "reference", "status", "version", "created_at", "updated_at").
		Where("id = ?", id).
		Get(data)
	if err != nil {
		return nil, oops.With("operation", "notification.get").With("notification_id", id).Wrap(err)
	}
	if !found {
		return nil, oops.With("operation", "notification.get").With("notification_id", id).Wrap(domain.ErrNotificationNotFound)
	}
	notification, err := notificationFromDO(data)
	if err != nil {
		return nil, oops.With("operation", "notification.rehydrate").With("notification_id", id).Wrap(err)
	}
	return notification, nil
}

// Save implements domain.Repository, inserting at version 1 and incrementing
// the version on update.
func (r *notificationRepository) Save(ctx context.Context, notification *domain.WelcomeNotification) error {
	if notification == nil {
		return oops.With("operation", "notification.save").Wrap(errors.New("nil aggregate"))
	}
	session, err := r.db.Session(ctx)
	if err != nil {
		return oops.With("operation", "notification.save").With("notification_id", notification.ID).Wrap(err)
	}
	data := notificationToDO(notification)
	now := database.NewTimestamp(time.Now().UTC())

	if notification.Version == 0 {
		data.Version = 1
		data.CreatedAt = now
		data.UpdatedAt = now
		affected, err := session.Insert(data)
		if err != nil {
			return oops.With("operation", "notification.insert").With("notification_id", notification.ID).Wrap(err)
		}
		if affected != 1 {
			return oops.With("operation", "notification.insert").With("notification_id", notification.ID).Wrap(sql.ErrNoRows)
		}
		return nil
	}

	data.UpdatedAt = now
	affected, err := session.
		Cols("status", "updated_at").
		Incr("version").
		Where("id = ? AND version = ?", notification.ID, notification.Version).
		Update(data)
	if err != nil {
		return oops.With("operation", "notification.update").
			With("notification_id", notification.ID).
			With("version", notification.Version).
			Wrap(err)
	}
	if affected != 1 {
		return oops.With("operation", "notification.update").
			With("notification_id", notification.ID).
			With("version", notification.Version).
			Wrap(domain.ErrConcurrentModification)
	}
	return nil
}
