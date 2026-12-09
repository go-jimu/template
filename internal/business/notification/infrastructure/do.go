package infrastructure

import "github.com/go-jimu/template/internal/pkg/database"

// welcomeNotificationDO is a row of welcome_notification. Its tags quote each
// column name, so xorm reads none of them as a feature keyword.
type welcomeNotificationDO struct {
	ID               string             `xorm:"'id' pk"`
	RecipientAddress string             `xorm:"'recipient_address'"`
	RecipientName    string             `xorm:"'recipient_name'"`
	Reference        string             `xorm:"'reference'"`
	Status           uint8              `xorm:"'status'"`
	Version          int                `xorm:"'version'"`
	CreatedAt        database.Timestamp `xorm:"'created_at'"`
	UpdatedAt        database.Timestamp `xorm:"'updated_at'"`
}

func (welcomeNotificationDO) TableName() string { return "welcome_notification" }
