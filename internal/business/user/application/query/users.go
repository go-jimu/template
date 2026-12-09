// Package query is the User context's read side: it serves read models
// straight from a Repository, without the Aggregate, a transaction, or the
// write-side Application.
package query

import "context"

const (
	defaultPageSize = 20
	maximumPageSize = 100
)

// ListUsers is the list query from a Transport adapter, not yet normalized.
type ListUsers struct {
	NamePrefix string
	PageSize   int
	// After is a UserPage.NextCursor; empty starts from the newest User.
	After string
}

// Users serves User reads.
type Users struct {
	repository Repository
}

// NewUsers creates the User read side.
func NewUsers(repository Repository) *Users {
	return &Users{repository: repository}
}

// Get returns one User read model.
func (q *Users) Get(ctx context.Context, userID string) (User, error) {
	return q.repository.Get(ctx, userID)
}

// List returns one page, newest User first; a page size below 1 means 20 and one above 100 means 100.
func (q *Users) List(ctx context.Context, input ListUsers) (UserPage, error) {
	pageSize := input.PageSize
	if pageSize < 1 {
		pageSize = defaultPageSize
	}
	if pageSize > maximumPageSize {
		pageSize = maximumPageSize
	}
	return q.repository.List(ctx, ListFilter{
		NamePrefix: input.NamePrefix,
		Limit:      pageSize,
		After:      input.After,
	})
}
