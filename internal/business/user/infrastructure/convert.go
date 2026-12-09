package infrastructure

import (
	"errors"

	"github.com/go-jimu/components/event"
	"github.com/go-jimu/template/internal/business/user/application/query"
	"github.com/go-jimu/template/internal/business/user/domain"
	"github.com/samber/oops"
)

// errCorruptUser means a stored row does not restore a valid User: a server
// fault that reaches the client as an internal error.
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

// userFromDO restores a User, reporting an invalid row as errCorruptUser rather than domain.ErrInvalidUser.
func userFromDO(data *userDO) (*domain.User, error) {
	if data.Version < 1 {
		return nil, oops.With("user_id", data.ID).
			With("version", data.Version).
			Wrap(errCorruptUser)
	}
	user := &domain.User{
		ID:             data.ID,
		Name:           data.Name,
		Email:          data.Email,
		HashedPassword: append([]byte(nil), data.Password...),
		Version:        data.Version,
		Events:         event.NewCollection(),
	}
	if err := user.Validate(); err != nil {
		return nil, oops.With("user_id", data.ID).
			With("validation_error", err.Error()).
			Wrap(errCorruptUser)
	}
	return user, nil
}

func userReadModelFromDO(data *userDO) query.User {
	return query.User{ID: data.ID, Name: data.Name, Email: data.Email}
}
