package infrastructure

import "time"

// welcomeNotificationDO is a row of welcome_notification.
type welcomeNotificationDO struct {
	ID               string    `db:"id"`
	RecipientAddress string    `db:"recipient_address"`
	RecipientName    string    `db:"recipient_name"`
	Reference        string    `db:"reference"`
	Status           uint8     `db:"status"`
	Version          int       `db:"version"`
	CreatedAt        time.Time `db:"created_at"`
	UpdatedAt        time.Time `db:"updated_at"`
}
