package idempotency_test

import (
	"strings"
	"testing"

	"github.com/go-jimu/template/internal/pkg/runtime/idempotency"
)

func TestConfigValidate(t *testing.T) {
	valid := idempotency.Config{Lease: "30s", Retention: "24h", PurgeInterval: "1h"}
	if err := valid.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*idempotency.Config){
		"missing lease":               func(c *idempotency.Config) { c.Lease = "" },
		"zero retention":              func(c *idempotency.Config) { c.Retention = "0s" },
		"negative purge interval":     func(c *idempotency.Config) { c.PurgeInterval = "-1m" },
		"retention below lease":       func(c *idempotency.Config) { c.Retention = "10s" },
		"owner wider than its column": func(c *idempotency.Config) { c.Owner = strings.Repeat("o", 192) },
	} {
		t.Run(name, func(t *testing.T) {
			invalid := valid
			mutate(&invalid)
			if err := invalid.Validate(); err == nil {
				t.Fatal("Validate() = nil, want an error")
			}
		})
	}
}
