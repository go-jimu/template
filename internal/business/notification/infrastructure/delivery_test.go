package infrastructure

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/go-jimu/components/logging"
	"github.com/go-jimu/template/internal/business/notification/application"
)

// Intent: the stand-in delivery is observable by its notification ID and
// keeps the recipient's personal data out of the log.
func TestLogDeliveryLogsTheNotificationOnly(t *testing.T) {
	var logs bytes.Buffer
	ctx := logging.NewContext(context.Background(), slog.New(slog.NewJSONHandler(&logs, nil)))
	err := NewLogDelivery().DeliverWelcome(ctx, application.Welcome{
		NotificationID: "notification-1",
		Recipient:      application.Recipient{Address: "alice@example.com", DisplayName: "Alice"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logs.String(), `"notification_id":"notification-1"`) {
		t.Fatalf("log %q does not name the notification", logs.String())
	}
	if strings.Contains(logs.String(), "alice@example.com") || strings.Contains(logs.String(), "Alice") {
		t.Fatalf("log %q contains personal data", logs.String())
	}
}
