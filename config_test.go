package main

import (
	"encoding/base64"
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
screenshot:
  hotkey: "F8"
deepseek:
  base_url: "https://example.com/v1"
  model: "test-model"
  timeout_seconds: 30
feishu:
  app_id: "cli_test"
  bitable_url: "https://example.feishu.cn/wiki/test"
storage:
  history_db: "D:/data/history.db"
secrets:
  deepseek_api_key: "test-deepseek-key"
  feishu_app_secret: "test-feishu-secret"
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
	if cfg.Screenshot.Hotkey != "F8" {
		t.Errorf("Screenshot.Hotkey = %q, want %q", cfg.Screenshot.Hotkey, "F8")
	}
	if cfg.DeepSeek.BaseURL != "https://example.com/v1" || cfg.DeepSeek.Model != "test-model" || cfg.DeepSeek.TimeoutSeconds != 30 {
		t.Errorf("DeepSeek = %+v, want custom values", cfg.DeepSeek)
	}
	if cfg.Feishu.AppID != "cli_test" || cfg.Feishu.BitableURL != "https://example.feishu.cn/wiki/test" {
		t.Errorf("Feishu = %+v, want custom values", cfg.Feishu)
	}
	if cfg.Storage.HistoryDB != "D:/data/history.db" {
		t.Errorf("Storage.HistoryDB = %q, want %q", cfg.Storage.HistoryDB, "D:/data/history.db")
	}
	if cfg.Secrets.DeepSeekAPIKey != "test-deepseek-key" {
		t.Errorf("Secrets.DeepSeekAPIKey = %q, want %q", cfg.Secrets.DeepSeekAPIKey, "test-deepseek-key")
	}
	if cfg.Secrets.FeishuAppSecret != "test-feishu-secret" {
		t.Errorf("Secrets.FeishuAppSecret = %q, want %q", cfg.Secrets.FeishuAppSecret, "test-feishu-secret")
	}
	if !cfg.DeepSeekConfigured() {
		t.Error("DeepSeekConfigured() = false, want true")
	}
	if !cfg.FeishuConfigured() {
		t.Error("FeishuConfigured() = false, want true")
	}
}

func TestDefaultConfigScreenshotDeepSeekFeishu(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.Screenshot.Hotkey == "" {
		t.Error("Screenshot.Hotkey is empty")
	}
	if cfg.DeepSeek.Timeout() <= 0 {
		t.Error("DeepSeek.Timeout() must be positive")
	}
	if cfg.DeepSeekConfigured() {
		t.Error("DeepSeekConfigured() = true for default config without secrets")
	}
	if cfg.FeishuConfigured() {
		t.Error("FeishuConfigured() = true for default config without credentials")
	}
}

func TestLoadConfigFileRejectsInvalidIntegrationSettings(t *testing.T) {
	tests := map[string]string{
		"empty hotkey": `
screenshot:
  hotkey: ""
`,
		"invalid deepseek url": `
deepseek:
  base_url: "not-a-url"
`,
		"invalid deepseek timeout": `
deepseek:
  timeout_seconds: 0
`,
		"invalid bitable url": `
feishu:
  bitable_url: "not-a-url"
`,
	}

	for name, content := range tests {
		t.Run(name, func(t *testing.T) {
			path := writeTestConfig(t, t.TempDir(), configFileName, content)
			if _, err := loadConfigFile(path); err == nil {
				t.Fatal("loadConfigFile() error = nil, want validation error")
			}
		})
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

func TestEmbeddedConfigFallback(t *testing.T) {
	old := embeddedConfigYAMLBase64
	t.Cleanup(func() { embeddedConfigYAMLBase64 = old })
	raw := []byte(`app:
  name: "内置应用"
  version: "1.2.3"
  description: "内置配置"
  environment: "production"
screenshot:
  hotkey: "Ctrl+Shift+S"
deepseek:
  base_url: "https://api.deepseek.com"
  model: "deepseek-flash"
  timeout_seconds: 90
feishu:
  app_id: "cli_embedded_test"
  bitable_url: "https://example.feishu.cn/wiki/embedded"
storage:
  history_db: ""
secrets:
  deepseek_api_key: "embedded-deepseek-placeholder"
  feishu_app_secret: "embedded-feishu-placeholder"
`)
	embeddedConfigYAMLBase64 = base64.StdEncoding.EncodeToString(raw)

	cfg, path, err := loadConfigFromPathsWithPath([]string{filepath.Join(t.TempDir(), "missing.yaml")})
	if err != nil {
		t.Fatalf("loadConfigFromPathsWithPath() error = %v", err)
	}
	if cfg.App.Name != "内置应用" || cfg.App.Version != "1.2.3" {
		t.Errorf("embedded App = %+v", cfg.App)
	}
	if !cfg.DeepSeekConfigured() || !cfg.FeishuConfigured() {
		t.Errorf("embedded config not recognized as configured")
	}
	if cfg.Secrets.DeepSeekAPIKey != "embedded-deepseek-placeholder" || cfg.Secrets.FeishuAppSecret != "embedded-feishu-placeholder" {
		t.Errorf("embedded secrets were not loaded")
	}
	if !filepath.IsAbs(path) && filepath.Base(path) != configFileName {
		t.Errorf("fallback config path = %q, want default config path", path)
	}

	// Saving a hotkey when no file exists must preserve embedded config values.
	newPath := filepath.Join(t.TempDir(), "nested", configFileName)
	if err := saveHotkey(newPath, "F8"); err != nil {
		t.Fatalf("saveHotkey() error = %v", err)
	}
	loaded, err := loadConfigFile(newPath)
	if err != nil {
		t.Fatalf("loadConfigFile() error = %v", err)
	}
	if loaded.Screenshot.Hotkey != "F8" || loaded.Secrets.DeepSeekAPIKey != "embedded-deepseek-placeholder" ||
		loaded.Feishu.BitableURL != "https://example.feishu.cn/wiki/embedded" {
		t.Errorf("saved config lost embedded values: %+v", loaded)
	}
}
