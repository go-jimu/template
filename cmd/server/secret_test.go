package main

import (
	"os"
	"path/filepath"
	"testing"

	"go.yaml.in/yaml/v3"
)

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
