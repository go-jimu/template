package messagebus

import (
	"log/slog"

	"github.com/go-jimu/components/message/inbox"
	"github.com/go-jimu/template/internal/jimu"
	"go.uber.org/fx"
)

// Module provides the Kafka publisher and consumer and the Inbox, and runs the
// consumer and the Inbox's purge loop.
var Module = fx.Module(
	"internal.messagebus",
	fx.Provide(NewKafka),
	fx.Provide(NewInbox),
	jimu.Contribute(func(consuming Consuming) jimu.Runtime {
		return jimu.Runtime{Name: "messagebus.kafka", Stage: jimu.StageConsume, Service: consuming.Service}
	}),
	jimu.Contribute(func(messages *inbox.Inbox, logger *slog.Logger) jimu.Runtime {
		return jimu.Background("inbox", jimu.StageMaintain, messages, logger)
	}),
)
