package query

import "context"

// Repository serves the User context's product read models.
type Repository interface {
	// Get returns the User with the ID, or domain.ErrUserNotFound.
	Get(context.Context, string) (User, error)
	// List returns one page of the Users that match the filter, newest first.
	List(context.Context, ListFilter) (UserPage, error)
}

// ListFilter selects one keyset page of the User list.
type ListFilter struct {
	NamePrefix string
	Limit      int
	// After is the previous page's last User ID; UUIDv7 IDs sort by creation.
	After string
}
