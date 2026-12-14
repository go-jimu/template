package infrastructure

import "github.com/go-jimu/template/internal/pkg/runtime/database"

// userDO is a row of user_account.
type userDO struct {
	ID        string
	Name      string
	Password  []byte
	Email     string
	Version   int
	CreatedAt database.Timestamp
	UpdatedAt database.Timestamp
	DeletedAt database.Timestamp
}

const userColumns = "id, name, password, email, version, created_at, updated_at, deleted_at"

func (d *userDO) fields() []any {
	return []any{&d.ID, &d.Name, &d.Password, &d.Email, &d.Version, &d.CreatedAt, &d.UpdatedAt, &d.DeletedAt}
}
