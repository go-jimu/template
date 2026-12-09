package infrastructure

import (
	"errors"

	"github.com/samber/oops"

	"github.com/go-jimu/components/event"
	"github.com/go-jimu/template/internal/business/user/application/query"
	"github.com/go-jimu/template/internal/business/user/domain"
)

// errCorruptUser means a stored row is structurally broken: a server fault
// that reaches the client as an internal error.
var errCorruptUser = errors.New("stored user is invalid")

func userToDO(user *domain.User) *userDO {
	return &userDO{
		ID:       user.ID,
		Name:     user.Name,
		Password: append([]byte(nil), user.HashedPassword...),
		Email:    user.Email,
		Version:  user.Version,
	}
}

// userFromDO restores a User, checking only the row's structure (an ID, a
// password hash, version >= 1) and reporting a broken row as errCorruptUser:
// business invariants held when the row was written, and tightening one for
// stored rows is a data migration.
func userFromDO(data *userDO) (*domain.User, error) {
	if data.ID == "" || len(data.Password) == 0 || data.Version < 1 {
		return nil, oops.With("user_id", data.ID, "version", data.Version).Wrap(errCorruptUser)
	}
	return &domain.User{
		ID:             data.ID,
		Name:           data.Name,
		Email:          data.Email,
		HashedPassword: append([]byte(nil), data.Password...),
		Version:        data.Version,
		Events:         event.NewCollection(),
	}, nil
}

func userReadModelFromDO(data *userDO) query.User {
	return query.User{ID: data.ID, Name: data.Name, Email: data.Email}
}
