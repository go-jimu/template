package application

import "github.com/go-jimu/template/internal/business/user/domain"

// User is a write use case's result for Transport adapters.
type User struct {
	ID    string
	Name  string
	Email string
}

// AssembleUserEntity maps a User Aggregate to its result; nil stays nil.
func AssembleUserEntity(entity *domain.User) *User {
	if entity == nil {
		return nil
	}
	return &User{ID: entity.ID, Name: entity.Name, Email: entity.Email}
}
