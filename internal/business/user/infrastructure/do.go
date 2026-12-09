package infrastructure

import "github.com/go-jimu/template/internal/pkg/database"

// userDO is a row of user_account. Its tags quote each column name, so xorm
// reads none of them as a feature keyword: an unquoted `version` would turn
// on xorm's own optimistic locking on top of Save's.
type userDO struct {
	ID        string             `xorm:"'id' pk"`
	Name      string             `xorm:"'name'"`
	Password  []byte             `xorm:"'password'"`
	Email     string             `xorm:"'email'"`
	Version   int                `xorm:"'version'"`
	CreatedAt database.Timestamp `xorm:"'created_at'"`
	UpdatedAt database.Timestamp `xorm:"'updated_at'"`
	DeletedAt database.Timestamp `xorm:"'deleted_at'"`
}

func (userDO) TableName() string { return "user_account" }
