package domain

import "context"

// Repository is the write-side collection for WelcomeNotification Aggregate
// Roots.
type Repository interface {
	// Get returns the WelcomeNotification with the ID, or
	// ErrNotificationNotFound.
	Get(context.Context, string) (*WelcomeNotification, error)
	// Save inserts a notification whose Version is 0, or updates one whose
	// Version still matches the stored row, and returns
	// ErrConcurrentModification when it does not. Save leaves the
	// notification's Version as it was, so a saved instance is spent: a
	// further change starts from a fresh Get.
	Save(context.Context, *WelcomeNotification) error
}
