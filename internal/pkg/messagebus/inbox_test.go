package messagebus_test

import (
	"testing"

	"github.com/go-jimu/template/internal/pkg/messagebus"
)

func TestInboxConfigValidate(t *testing.T) {
	valid := messagebus.InboxConfig{Retention: "168h", PurgeInterval: "1h"}
	if err := valid.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, invalid := range map[string]messagebus.InboxConfig{
		"missing retention":    {PurgeInterval: "1h"},
		"zero retention":       {Retention: "0s", PurgeInterval: "1h"},
		"negative purge":       {Retention: "168h", PurgeInterval: "-1m"},
		"unparseable interval": {Retention: "168h", PurgeInterval: "hourly"},
	} {
		t.Run(name, func(t *testing.T) {
			if err := invalid.Validate(); err == nil {
				t.Fatal("Validate() = nil, want an error")
			}
		})
	}
}
