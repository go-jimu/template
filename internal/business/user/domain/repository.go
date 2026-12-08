package domain

import "context"

// Repository is the write-side collection for User Aggregate Roots.
type Repository interface {
	// Get returns the User with the ID, or ErrUserNotFound.
	Get(context.Context, string) (*User, error)
	// Save inserts a User whose Version is 0, or updates one whose Version
	// still matches the stored row, and returns ErrConcurrentModification
	// when it does not. Save leaves the User's Version as it was, so a saved
	// instance is spent: a further change starts from a fresh Get.
	Save(context.Context, *User) error
}
