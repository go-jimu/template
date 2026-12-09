package main

import (
	"errors"
	"reflect"
	"testing"

	"github.com/go-jimu/components/config/loader"
	"go.uber.org/fx"
)

// The shipped defaults validate, and the Fx graph wires every constructor
// without connecting to its backends.
func TestDefaultsWireTheApplication(t *testing.T) {
	option := loadOption(t, "../../configs/server")
	if err := validate(option); err != nil {
		t.Fatalf("configs/server defaults: %v", err)
	}
	if err := fx.ValidateApp(application(option)); err != nil {
		t.Fatal(err)
	}
}

func loadOption(t *testing.T, dir string) Option {
	t.Helper()
	var option Option
	if err := loader.Load(&option, loader.WithConfigurationDirectory(dir, "defaults")); err != nil {
		t.Fatal(err)
	}
	return option
}

// validate runs the start-time configuration check of every component in Option.
func validate(option Option) error {
	var errs []error
	fields := reflect.ValueOf(option)
	for i := range fields.NumField() {
		if section, ok := fields.Field(i).Interface().(interface{ Validate() error }); ok {
			errs = append(errs, section.Validate())
		}
	}
	return errors.Join(errs...)
}
