package infrastructure

import (
	"context"
	"log/slog"

	"github.com/go-jimu/components/logging"
	"github.com/go-jimu/template/internal/business/notification/application"
)

// logDelivery stands in for a real provider: the template's observable
// delivery is this log line. A real adapter passes NotificationID to its
// provider as the deduplication key, since a delivery may repeat.
type logDelivery struct{}

var _ application.WelcomeDeliveryPort = logDelivery{}

// NewLogDelivery creates the stand-in delivery.
func NewLogDelivery() application.WelcomeDeliveryPort { return logDelivery{} }

// DeliverWelcome logs the delivery. The address and name are personal data
// and stay out of the log.
func (logDelivery) DeliverWelcome(ctx context.Context, welcome application.Welcome) error {
	logging.FromContext(ctx).InfoContext(ctx, "welcome notification delivered",
		slog.String("operation", "notification.deliver_welcome"),
		slog.String("notification_id", welcome.NotificationID),
	)
	return nil
}
