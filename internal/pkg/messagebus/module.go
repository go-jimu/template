package messagebus

import (
	"log/slog"

	"github.com/go-jimu/components/message/inbox"
	"github.com/go-jimu/template/internal/pkg"
	"go.uber.org/fx"
)

// Module provides the Kafka publisher and consumer and the Inbox, and runs the
// consumer and the Inbox's purge loop.
var Module = fx.Module(
	"internal.messagebus",
	fx.Provide(NewKafka),
	fx.Provide(NewInbox),
	pkg.Contribute(func(consuming Consuming) pkg.Runtime {
		return pkg.Runtime{Name: "messagebus.kafka", Stage: pkg.StageConsume, Service: consuming.Service}
	}),
	pkg.Contribute(func(messages *inbox.Inbox, logger *slog.Logger) pkg.Runtime {
		return pkg.Background("inbox", pkg.StageMaintain, messages, logger)
	}),
)
