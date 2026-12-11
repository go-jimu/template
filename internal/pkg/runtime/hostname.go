package runtime

import (
	"log/slog"
	"os"

	"github.com/go-jimu/components/logging"
)

// Hostname returns the host's name for a lease owner, or "" after a Warn log
// when the host has none, so the component falls back to a random name.
func Hostname(logger *slog.Logger) string {
	name, err := os.Hostname()
	if err != nil {
		logger.Warn("hostname unavailable; lease owner falls back to a random name", logging.Error(err))
		return ""
	}
	return name
}
