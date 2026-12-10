package infrastructure

import "time"

// userDO is a row of user_account; DeletedAt is nil for an active User.
type userDO struct {
	ID        string     `db:"id"`
	Name      string     `db:"name"`
	Password  []byte     `db:"password"`
	Email     string     `db:"email"`
	Version   int        `db:"version"`
	CreatedAt time.Time  `db:"created_at"`
	UpdatedAt time.Time  `db:"updated_at"`
	DeletedAt *time.Time `db:"deleted_at"`
}
