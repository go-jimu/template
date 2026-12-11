package database

import "go.uber.org/fx"

// Module provides the MySQL driver, the database handle and its Transactor.
var Module = fx.Module(
	"internal.database",
	fx.Provide(NewMySQLDriver),
	fx.Provide(NewDB),
	fx.Provide(NewTransactor),
)
