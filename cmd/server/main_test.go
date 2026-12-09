package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-jimu/components/config/loader"
	"go.uber.org/fx"
	"go.yaml.in/yaml/v3"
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

// The Kubernetes Secret, which replaces defaults.yml whole, validates as the
// server does.
func TestKubernetesSecretConfigValidates(t *testing.T) {
	raw, err := os.ReadFile("../../deployments/kubernetes/secret.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var secret struct {
		StringData map[string]string `yaml:"stringData"`
	}
	if err = yaml.Unmarshal(raw, &secret); err != nil {
		t.Fatal(err)
	}
	defaults, ok := secret.StringData["defaults.yml"]
	if !ok {
		t.Fatal("the Secret has no defaults.yml")
	}
	dir := t.TempDir()
	if err = os.WriteFile(filepath.Join(dir, "defaults.yml"), []byte(defaults), 0o600); err != nil {
		t.Fatal(err)
	}
	if err = validate(loadOption(t, dir)); err != nil {
		t.Fatalf("Kubernetes Secret defaults.yml: %v", err)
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

// validate runs each component's start-time configuration check.
func validate(option Option) error {
	return errors.Join(
		option.MySQL.Validate(),
		option.EventBus.Validate(),
		option.Idempotency.Validate(),
		option.Kafka.Validate(),
		option.Inbox.Validate(),
		option.Task.Validate(),
		option.Connect.Validate(),
	)
}
