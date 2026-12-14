package infrastructure

import "github.com/go-jimu/template/internal/pkg/runtime/database"

// welcomeNotificationDO is a row of welcome_notification.
type welcomeNotificationDO struct {
	ID               string
	RecipientAddress string
	RecipientName    string
	Reference        string
	Status           uint8
	Version          int
	CreatedAt        database.Timestamp
	UpdatedAt        database.Timestamp
}

const welcomeNotificationColumns = "id, recipient_address, recipient_name, reference, status, version, created_at, updated_at"

func (d *welcomeNotificationDO) fields() []any {
	return []any{&d.ID, &d.RecipientAddress, &d.RecipientName, &d.Reference, &d.Status, &d.Version, &d.CreatedAt, &d.UpdatedAt}
}
