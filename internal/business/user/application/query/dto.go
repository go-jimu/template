package query

// User is the read model of one User.
type User struct {
	ID    string
	Name  string
	Email string
}

// UserPage is one page of Users, newest first.
type UserPage struct {
	Users []User
	// NextCursor continues after this page; empty on the last one.
	NextCursor string
}
