package query

import "context"

// Repository serves the User context's product read models.
type Repository interface {
	// Get returns the User with the ID, or an error matching
	// domain.ErrUserNotFound.
	Get(context.Context, string) (User, error)
	// List returns one page of the Users that match the filter, newest first.
	List(context.Context, ListFilter) (UserPage, error)
}

// ListFilter selects one keyset page of the User list; Users.List normalizes
// its Limit.
type ListFilter struct {
	NamePrefix string
	Limit      int
	// After is the ID of the last User on the previous page. User IDs are
	// UUIDv7, so ID order is creation order.
	After string
}
