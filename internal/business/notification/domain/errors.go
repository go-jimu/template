package domain

import "errors"

var (
	// ErrNotificationNotFound means the requested WelcomeNotification does
	// not exist.
	ErrNotificationNotFound = errors.New("welcome notification not found")
	// ErrConcurrentModification means a stale Aggregate version was saved.
	ErrConcurrentModification = errors.New("welcome notification was modified concurrently")
	// ErrInvalidNotification means notification data breaks an invariant.
	ErrInvalidNotification = errors.New("invalid welcome notification")
	// ErrAlreadySent means the notification was already delivered.
	ErrAlreadySent = errors.New("welcome notification was already sent")
)
