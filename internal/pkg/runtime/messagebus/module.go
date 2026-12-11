package messagebus

import (
	"log/slog"

	"github.com/go-jimu/components/message/inbox"
	"github.com/go-jimu/template/internal/pkg/runtime"
	"go.uber.org/fx"
)

// Module provides the Kafka publisher and consumer and the Inbox, and runs the
// consumer and the Inbox's purge loop.
var Module = fx.Module(
	"internal.messagebus",
	fx.Provide(NewKafka),
	fx.Provide(NewInbox),
	runtime.Contribute(func(consuming Consuming) runtime.Runtime {
		return runtime.Runtime{Name: "messagebus.kafka", Stage: runtime.StageConsume, Service: consuming.Service}
	}),
	runtime.Contribute(func(messages *inbox.Inbox, logger *slog.Logger) runtime.Runtime {
		return runtime.Background("inbox", runtime.StageMaintain, messages, logger)
	}),
)
