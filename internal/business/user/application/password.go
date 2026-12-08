package application

import "context"

// ChangePassword is the protocol-neutral input for replacing credentials.
type ChangePassword struct {
	UserID          string
	CurrentPassword string
	NewPassword     string
}

// ChangePassword loads one User and applies the credential behavior outside
// any transaction, then saves the User and dispatches its Domain Events in
// one transaction, so PasswordChanged is recorded exactly when the new
// password is. The transaction holds only those writes: the load and the
// password hashing take no connection from it, and the optimistic lock in
// Save rejects a User changed since the load.
func (a *Application) ChangePassword(ctx context.Context, cmd ChangePassword) error {
	user, err := a.repository.Get(ctx, cmd.UserID)
	if err != nil {
		return err
	}
	if err = user.ChangePassword(cmd.CurrentPassword, cmd.NewPassword); err != nil {
		return err
	}
	return a.transactor.Within(ctx, func(ctx context.Context) error {
		if err := a.repository.Save(ctx, user); err != nil {
			return err
		}
		return a.dispatcher.DispatchAll(ctx, user.Events.Drain())
	})
}
