package database

import "go.uber.org/fx"

// Module provides the MySQL pool, the database handle and its Transactor.
var Module = fx.Module(
	"internal.database",
	fx.Provide(NewPool),
	fx.Provide(NewDB),
	fx.Provide(NewTransactor),
)
