package infrastructure

import (
	"errors"

	"github.com/go-jimu/components/event"
	"github.com/go-jimu/template/internal/business/user/application/query"
	"github.com/go-jimu/template/internal/business/user/domain"
	"github.com/samber/oops"
)

// errCorruptUser means a stored user_account row does not restore a valid
// User. It is a server fault, not the caller's invalid input, so it does not
// match domain.ErrInvalidUser and reaches the client as an internal error.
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
	// The validation error keeps its text but not its identity, which would
	// make the row the caller's fault.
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
