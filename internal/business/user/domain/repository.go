package domain

import "context"

// Repository is the write-side collection for User Aggregate Roots.
type Repository interface {
	// Get returns the User with the ID, or ErrUserNotFound.
	Get(context.Context, string) (*User, error)
	// Save inserts a User whose Version is 0, or updates one whose Version
	// matches the stored row and returns ErrConcurrentModification when it
	// does not. A saved instance keeps its old Version, so a further change
	// starts from a fresh Get.
	Save(context.Context, *User) error
}
