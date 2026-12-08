package application

import "context"

// ChangePassword is the protocol-neutral input for replacing credentials.
type ChangePassword struct {
	UserID          string
	CurrentPassword string
	NewPassword     string
}

// ChangePassword loads one User, applies the credential behavior, and saves
// it with its Domain Events in one transaction, so PasswordChanged is recorded
// exactly when the new password is. The optimistic lock rejects a concurrent
// change.
func (a *Application) ChangePassword(ctx context.Context, cmd ChangePassword) error {
	return a.transactor.Within(ctx, func(ctx context.Context) error {
		user, err := a.repository.Get(ctx, cmd.UserID)
		if err != nil {
			return err
		}
		if err = user.ChangePassword(cmd.CurrentPassword, cmd.NewPassword); err != nil {
			return err
		}
		if err = a.repository.Save(ctx, user); err != nil {
			return err
		}
		return a.dispatcher.DispatchAll(ctx, user.Events.Drain())
	})
}
