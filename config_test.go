package main

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTestConfig(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write test config: %v", err)
	}
	return path
}

func TestLoadConfigFile(t *testing.T) {
	path := writeTestConfig(t, t.TempDir(), configFileName, `
app:
  name: "custom-app"
  version: "1.2.3"
  description: "Custom description"
  environment: "production"
secrets:
  api_key: "test-key"
  api_secret: "test-secret"
`)

	cfg, err := loadConfigFile(path)
	if err != nil {
		t.Fatalf("loadConfigFile() error = %v", err)
	}

	if cfg.App.Name != "custom-app" {
		t.Errorf("App.Name = %q, want %q", cfg.App.Name, "custom-app")
	}
	if cfg.App.Version != "1.2.3" {
		t.Errorf("App.Version = %q, want %q", cfg.App.Version, "1.2.3")
	}
	if cfg.App.Description != "Custom description" {
		t.Errorf("App.Description = %q, want %q", cfg.App.Description, "Custom description")
	}
	if cfg.App.Environment != "production" {
		t.Errorf("App.Environment = %q, want %q", cfg.App.Environment, "production")
	}
	if cfg.Secrets.APIKey != "test-key" {
		t.Errorf("Secrets.APIKey = %q, want %q", cfg.Secrets.APIKey, "test-key")
	}
	if cfg.Secrets.APISecret != "test-secret" {
		t.Errorf("Secrets.APISecret = %q, want %q", cfg.Secrets.APISecret, "test-secret")
	}
}

func TestLoadConfigFileAppliesDefaultsForOmittedFields(t *testing.T) {
	path := writeTestConfig(t, t.TempDir(), configFileName, `
app:
  name: "only-name"
`)

	cfg, err := loadConfigFile(path)
	if err != nil {
		t.Fatalf("loadConfigFile() error = %v", err)
	}

	defaults := DefaultConfig()
	if cfg.App.Name != "only-name" {
		t.Errorf("App.Name = %q, want %q", cfg.App.Name, "only-name")
	}
	if cfg.App.Version != defaults.App.Version {
		t.Errorf("App.Version = %q, want default %q", cfg.App.Version, defaults.App.Version)
	}
	if cfg.App.Environment != defaults.App.Environment {
		t.Errorf("App.Environment = %q, want default %q", cfg.App.Environment, defaults.App.Environment)
	}
}

func TestLoadConfigFileRejectsUnknownFields(t *testing.T) {
	path := writeTestConfig(t, t.TempDir(), configFileName, `
app:
  name: "mhxy"
  typo_field: "unexpected"
`)

	if _, err := loadConfigFile(path); err == nil {
		t.Fatal("loadConfigFile() error = nil, want error for unknown field")
	}
}

func TestLoadConfigFileRejectsInvalidValues(t *testing.T) {
	path := writeTestConfig(t, t.TempDir(), configFileName, `
app:
  name: ""
`)

	if _, err := loadConfigFile(path); err == nil {
		t.Fatal("loadConfigFile() error = nil, want validation error")
	}
}

func TestLoadConfigFileRejectsMultipleDocuments(t *testing.T) {
	path := writeTestConfig(t, t.TempDir(), configFileName, `
app:
  name: "mhxy"
---
app:
  name: "other"
`)

	if _, err := loadConfigFile(path); err == nil {
		t.Fatal("loadConfigFile() error = nil, want error for multiple documents")
	}
}

func TestLoadConfigFromPathsUsesFirstExistingFile(t *testing.T) {
	dir := t.TempDir()
	firstDir := filepath.Join(dir, "first")
	secondDir := filepath.Join(dir, "second")
	if err := os.MkdirAll(firstDir, 0o755); err != nil {
		t.Fatalf("mkdir first: %v", err)
	}
	if err := os.MkdirAll(secondDir, 0o755); err != nil {
		t.Fatalf("mkdir second: %v", err)
	}

	first := writeTestConfig(t, firstDir, configFileName, "app:\n  name: \"first\"\n")
	second := writeTestConfig(t, secondDir, configFileName, "app:\n  name: \"second\"\n")

	cfg, err := loadConfigFromPaths([]string{filepath.Join(dir, "missing.yaml"), first, second})
	if err != nil {
		t.Fatalf("loadConfigFromPaths() error = %v", err)
	}
	if cfg.App.Name != "first" {
		t.Errorf("App.Name = %q, want %q", cfg.App.Name, "first")
	}
}

func TestLoadConfigFromPathsFallsBackToDefaults(t *testing.T) {
	cfg, err := loadConfigFromPaths([]string{filepath.Join(t.TempDir(), "missing.yaml")})
	if err != nil {
		t.Fatalf("loadConfigFromPaths() error = %v", err)
	}

	defaults := DefaultConfig()
	if cfg.App != defaults.App {
		t.Errorf("App = %+v, want default %+v", cfg.App, defaults.App)
	}
}

func TestLoadConfigUsesEnvOverride(t *testing.T) {
	path := writeTestConfig(t, t.TempDir(), "custom.yaml", `
app:
  name: "from-env"
  version: "2.0.0"
`)
	t.Setenv(configEnvVar, path)

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	if cfg.App.Name != "from-env" || cfg.App.Version != "2.0.0" {
		t.Errorf("App = %+v, want name from-env and version 2.0.0", cfg.App)
	}
}

func TestLoadConfigEnvOverrideMustExist(t *testing.T) {
	t.Setenv(configEnvVar, filepath.Join(t.TempDir(), "missing.yaml"))

	if _, err := LoadConfig(); err == nil {
		t.Fatal("LoadConfig() error = nil, want error for missing MHXY_CONFIG file")
	}
}
