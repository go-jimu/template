package infrastructure

import (
	"context"
	"log/slog"

	"github.com/go-jimu/components/logging"
	"github.com/go-jimu/template/internal/business/notification/application"
)

// logDelivery stands in for a real provider by logging the delivery.
type logDelivery struct{}

var _ application.WelcomeDeliveryPort = logDelivery{}

// NewLogDelivery creates the stand-in WelcomeDeliveryPort.
func NewLogDelivery() application.WelcomeDeliveryPort { return logDelivery{} }

// DeliverWelcome logs the notification ID only, keeping the recipient's
// personal data out of the log.
func (logDelivery) DeliverWelcome(ctx context.Context, welcome application.Welcome) error {
	logging.FromContext(ctx).InfoContext(ctx, "welcome notification delivered",
		slog.String("operation", "notification.deliver_welcome"),
		slog.String("notification_id", welcome.NotificationID),
	)
	return nil
}
