package eventbus_test

import (
	"testing"

	"github.com/go-jimu/template/internal/pkg/runtime/eventbus"
)

func validConfig() eventbus.Config {
	return eventbus.Config{BufferSize: 1, Workers: 1, HandlerTimeout: "1s"}
}

func TestConfigValidate(t *testing.T) {
	if err := validConfig().Validate(); err != nil {
		t.Fatal(err)
	}
	invalid := validConfig()
	invalid.HandlerTimeout = "0s"
	if err := invalid.Validate(); err == nil {
		t.Fatal("Validate() error = nil for a zero handler-timeout")
	}
}
