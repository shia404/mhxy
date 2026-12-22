package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveHotkeyPreservesOtherConfig(t *testing.T) {
	path := writeTestConfig(t, t.TempDir(), configFileName, `# 顶部注释保留
app:
  name: "测试应用"
  version: "1.2.3"
  description: "测试描述"
  environment: "development"

screenshot:
  hotkey: "Ctrl+Shift+S" # 快捷键注释保留

deepseek:
  base_url: "https://api.deepseek.com"
  model: "deepseek-flash"
  timeout_seconds: 90

feishu:
  app_id: "cli_test"
  bitable_url: "https://example.feishu.cn/wiki/test"

storage:
  history_db: ""

secrets:
  deepseek_api_key: "secret-deepseek-test"
  feishu_app_secret: "secret-feishu-test"
`)

	if err := saveHotkey(path, "Ctrl+Alt+K"); err != nil {
		t.Fatalf("saveHotkey() error = %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	text := string(raw)
	for _, want := range []string{"# 顶部注释保留", "# 快捷键注释保留", "secret-deepseek-test", "secret-feishu-test"} {
		if !strings.Contains(text, want) {
			t.Errorf("saved config lost %q:\n%s", want, text)
		}
	}

	cfg, err := loadConfigFile(path)
	if err != nil {
		t.Fatalf("loadConfigFile() error = %v", err)
	}
	if cfg.Screenshot.Hotkey != "Ctrl+Alt+K" {
		t.Errorf("Hotkey = %q, want Ctrl+Alt+K", cfg.Screenshot.Hotkey)
	}
	if cfg.App.Name != "测试应用" || cfg.App.Version != "1.2.3" {
		t.Errorf("App changed unexpectedly: %+v", cfg.App)
	}
	if cfg.Feishu.AppID != "cli_test" || cfg.Feishu.BitableURL != "https://example.feishu.cn/wiki/test" {
		t.Errorf("Feishu settings changed unexpectedly: %+v", cfg.Feishu)
	}
	if cfg.Secrets.DeepSeekAPIKey != "secret-deepseek-test" || cfg.Secrets.FeishuAppSecret != "secret-feishu-test" {
		t.Error("secrets changed unexpectedly")
	}
}

func TestSaveHotkeyAddsMissingScreenshotSection(t *testing.T) {
	path := writeTestConfig(t, t.TempDir(), configFileName, `app:
  name: "测试应用"
  version: "1.0.0"
`)

	if err := saveHotkey(path, "F8"); err != nil {
		t.Fatalf("saveHotkey() error = %v", err)
	}
	cfg, err := loadConfigFile(path)
	if err != nil {
		t.Fatalf("loadConfigFile() error = %v", err)
	}
	if cfg.Screenshot.Hotkey != "F8" {
		t.Errorf("Hotkey = %q, want F8", cfg.Screenshot.Hotkey)
	}
	if cfg.App.Name != "测试应用" {
		t.Errorf("App.Name = %q, want 测试应用", cfg.App.Name)
	}
}

func TestSaveHotkeyCreatesMissingConfigFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", configFileName)
	if err := saveHotkey(path, "Ctrl+Shift+X"); err != nil {
		t.Fatalf("saveHotkey() error = %v", err)
	}
	cfg, err := loadConfigFile(path)
	if err != nil {
		t.Fatalf("loadConfigFile() error = %v", err)
	}
	if cfg.Screenshot.Hotkey != "Ctrl+Shift+X" {
		t.Errorf("Hotkey = %q, want Ctrl+Shift+X", cfg.Screenshot.Hotkey)
	}
	if cfg.App.Name != DefaultConfig().App.Name {
		t.Errorf("App.Name = %q, want default %q", cfg.App.Name, DefaultConfig().App.Name)
	}
	if cfg.DeepSeekConfigured() || cfg.FeishuConfigured() {
		t.Error("new default config should not contain credentials")
	}
}

func TestSaveHotkeyRejectsInvalidConfigWithoutModifyingIt(t *testing.T) {
	path := writeTestConfig(t, t.TempDir(), configFileName, "- just\n- a\n- list\n")
	if err := saveHotkey(path, "F8"); err == nil {
		t.Fatal("saveHotkey() error = nil, want error for non-mapping root")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if string(raw) != "- just\n- a\n- list\n" {
		t.Errorf("invalid config file was modified: %q", string(raw))
	}
}

func TestSaveHotkeyRejectsEmptyHotkey(t *testing.T) {
	path := filepath.Join(t.TempDir(), configFileName)
	if err := saveHotkey(path, "   "); err == nil {
		t.Fatal("saveHotkey(empty) error = nil, want error")
	}
}

func TestLoadConfigWithPathUsesEnvPath(t *testing.T) {
	path := writeTestConfig(t, t.TempDir(), "custom.yaml", `
app:
  name: "from-env"
screenshot:
  hotkey: "F9"
`)
	t.Setenv(configEnvVar, path)

	cfg, gotPath, err := LoadConfigWithPath()
	if err != nil {
		t.Fatalf("LoadConfigWithPath() error = %v", err)
	}
	if gotPath != path {
		t.Errorf("path = %q, want %q", gotPath, path)
	}
	if cfg.App.Name != "from-env" || cfg.Screenshot.Hotkey != "F9" {
		t.Errorf("cfg = name %q hotkey %q", cfg.App.Name, cfg.Screenshot.Hotkey)
	}
}

func TestLoadConfigFromPathsReturnsPath(t *testing.T) {
	dir := t.TempDir()
	path := writeTestConfig(t, dir, configFileName, "app:\n  name: \"x\"\n")
	cfg, gotPath, err := loadConfigFromPathsWithPath([]string{filepath.Join(dir, "missing.yaml"), path})
	if err != nil {
		t.Fatalf("loadConfigFromPathsWithPath() error = %v", err)
	}
	if gotPath != path || cfg.App.Name != "x" {
		t.Errorf("got path=%q name=%q", gotPath, cfg.App.Name)
	}

	missingCfg, missingPath, err := loadConfigFromPathsWithPath([]string{filepath.Join(dir, "missing.yaml")})
	if err != nil {
		t.Fatalf("fallback error = %v", err)
	}
	if missingCfg.App.Name != DefaultConfig().App.Name {
		t.Errorf("fallback App.Name = %q", missingCfg.App.Name)
	}
	if !strings.HasSuffix(missingPath, configFileName) {
		t.Errorf("fallback path = %q, want suffix %q", missingPath, configFileName)
	}
}
