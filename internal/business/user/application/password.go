package application

import "context"

// ChangePassword is the command of Application.ChangePassword.
type ChangePassword struct {
	UserID          string
	CurrentPassword string
	NewPassword     string
}

// ChangePassword replaces a User's password and records PasswordChanged, returning domain.ErrConcurrentModification when the User changed since its load.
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
