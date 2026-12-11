package outbox_test

import (
	"strings"
	"testing"

	"github.com/go-jimu/template/internal/pkg/runtime/outbox"
)

func validConfig() outbox.Config {
	return outbox.Config{
		Lease: "30s", PollInterval: "1s", Workers: 1, BatchSize: 1,
		MinBackoff: "1s", MaxBackoff: "1m", Retention: "24h",
	}
}

func TestConfigValidate(t *testing.T) {
	if err := validConfig().Validate(); err != nil {
		t.Fatal(err)
	}

	for name, mutate := range map[string]func(*outbox.Config){
		"missing lease":         func(c *outbox.Config) { c.Lease = "" },
		"zero poll":             func(c *outbox.Config) { c.PollInterval = "0s" },
		"zero workers":          func(c *outbox.Config) { c.Workers = 0 },
		"zero batch":            func(c *outbox.Config) { c.BatchSize = 0 },
		"max backoff below min": func(c *outbox.Config) { c.MaxBackoff = "500ms" },
		"negative retention":    func(c *outbox.Config) { c.Retention = "-1h" },
		"owner wider than its column": func(c *outbox.Config) {
			c.Owner = strings.Repeat("o", 192)
		},
	} {
		t.Run(name, func(t *testing.T) {
			invalid := validConfig()
			mutate(&invalid)
			if err := invalid.Validate(); err == nil {
				t.Fatal("Validate() error = nil")
			}
		})
	}
}
