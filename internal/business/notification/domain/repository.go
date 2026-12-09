package domain

import "context"

// Repository stores WelcomeNotification Aggregates.
type Repository interface {
	// Get returns the notification with the ID, or ErrNotificationNotFound.
	Get(context.Context, string) (*WelcomeNotification, error)
	// Save inserts a notification at Version 0 or updates one whose Version
	// still matches, returning ErrConcurrentModification otherwise; the saved
	// instance keeps its old Version, so reload it before changing it again.
	Save(context.Context, *WelcomeNotification) error
}
