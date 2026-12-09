package domain

import "errors"

// Errors of the Notification domain.
var (
	ErrNotificationNotFound   = errors.New("welcome notification not found")
	ErrConcurrentModification = errors.New("welcome notification was modified concurrently")
	ErrInvalidNotification    = errors.New("invalid welcome notification")
	ErrAlreadySent            = errors.New("welcome notification was already sent")
)
