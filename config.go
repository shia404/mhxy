package main

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	configEnvVar   = "MHXY_CONFIG"
	configFileName = "config.yaml"
)

// Config is the root runtime configuration loaded from config.yaml.
// It may contain secrets and must never be returned to the frontend or logged.
type Config struct {
	App        AppConfig        `yaml:"app"`
	Screenshot ScreenshotConfig `yaml:"screenshot"`
	DeepSeek   DeepSeekConfig   `yaml:"deepseek"`
	Feishu     FeishuConfig     `yaml:"feishu"`
	Storage    StorageConfig    `yaml:"storage"`
	Secrets    SecretsConfig    `yaml:"secrets"`
}

// AppConfig holds metadata for the running application.
type AppConfig struct {
	Name        string `yaml:"name"`
	Version     string `yaml:"version"`
	Description string `yaml:"description"`
	Environment string `yaml:"environment"`
}

// ScreenshotConfig controls the global capture shortcut.
type ScreenshotConfig struct {
	Hotkey string `yaml:"hotkey"`
}

// DeepSeekConfig holds non-secret settings for the vision API.
type DeepSeekConfig struct {
	BaseURL        string `yaml:"base_url"`
	Model          string `yaml:"model"`
	TimeoutSeconds int    `yaml:"timeout_seconds"`
}

// Timeout returns the HTTP timeout for DeepSeek requests.
func (c DeepSeekConfig) Timeout() time.Duration {
	return time.Duration(c.TimeoutSeconds) * time.Second
}

// FeishuConfig holds non-secret settings for the target Bitable (Base).
// Upload tables are selected dynamically from the server name recognized in
// each screenshot.
type FeishuConfig struct {
	AppID      string `yaml:"app_id"`
	BitableURL string `yaml:"bitable_url"`
}

// StorageConfig controls local data storage.
type StorageConfig struct {
	HistoryDB string `yaml:"history_db"`
}

// SecretsConfig holds local-only credentials. Fields are empty by default and
// must never be returned to the frontend or written to logs or docs.
type SecretsConfig struct {
	DeepSeekAPIKey  string `yaml:"deepseek_api_key"`
	FeishuAppSecret string `yaml:"feishu_app_secret"`
}

// DefaultConfig returns the built-in defaults used when no config file exists.
func DefaultConfig() Config {
	return Config{
		App: AppConfig{
			Name:        "梦幻西游助手",
			Version:     "0.1.0",
			Description: "梦幻西游助手桌面客户端",
			Environment: "development",
		},
		Screenshot: ScreenshotConfig{
			Hotkey: "Ctrl+Shift+S",
		},
		DeepSeek: DeepSeekConfig{
			BaseURL:        "https://api.deepseek.com",
			Model:          "deepseek-flash",
			TimeoutSeconds: 90,
		},
	}
}

// DeepSeekConfigured reports whether the DeepSeek client has its required
// settings. It never reveals any credential.
func (c Config) DeepSeekConfigured() bool {
	return strings.TrimSpace(c.Secrets.DeepSeekAPIKey) != "" &&
		strings.TrimSpace(c.DeepSeek.BaseURL) != "" &&
		strings.TrimSpace(c.DeepSeek.Model) != ""
}

// FeishuConfigured reports whether the Feishu client has its required settings.
func (c Config) FeishuConfigured() bool {
	return strings.TrimSpace(c.Feishu.AppID) != "" &&
		strings.TrimSpace(c.Secrets.FeishuAppSecret) != "" &&
		strings.TrimSpace(c.Feishu.BitableURL) != ""
}

// LoadConfig loads the global runtime configuration.
//
// MHXY_CONFIG takes precedence and must point to an existing file. Otherwise the
// search order is: working directory, executable directory, executable parent
// directory, then the user configuration directory. If no file is found the
// built-in defaults are returned.
func LoadConfig() (Config, error) {
	cfg, _, err := LoadConfigWithPath()
	return cfg, err
}

// LoadConfigWithPath loads the configuration and also returns the file path it
// was read from. When no config file exists the returned path is the default
// write location in the user configuration directory.
func LoadConfigWithPath() (Config, string, error) {
	if path := strings.TrimSpace(os.Getenv(configEnvVar)); path != "" {
		cfg, err := loadConfigFile(path)
		return cfg, path, err
	}

	return loadConfigFromPathsWithPath(configSearchPaths())
}

func defaultConfigWritePath() string {
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "mhxy", configFileName)
	}
	return configFileName
}

func configSearchPaths() []string {
	paths := []string{configFileName}

	if executable, err := os.Executable(); err == nil {
		dir := filepath.Dir(executable)
		paths = append(paths,
			filepath.Join(dir, configFileName),
			filepath.Join(dir, "..", configFileName),
		)
	}

	if dir, err := os.UserConfigDir(); err == nil {
		paths = append(paths, filepath.Join(dir, "mhxy", configFileName))
	}

	return paths
}

func loadConfigFromPaths(paths []string) (Config, error) {
	cfg, _, err := loadConfigFromPathsWithPath(paths)
	return cfg, err
}

func loadConfigFromPathsWithPath(paths []string) (Config, string, error) {
	for _, path := range paths {
		info, err := os.Stat(path)
		if err == nil && !info.IsDir() {
			cfg, err := loadConfigFile(path)
			return cfg, path, err
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return Config{}, "", fmt.Errorf("inspect config %q: %w", path, err)
		}
	}

	cfg, err := defaultRuntimeConfig()
	if err != nil {
		return Config{}, "", err
	}
	return cfg, defaultConfigWritePath(), nil
}

func loadConfigFile(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config %q: %w", path, err)
	}

	cfg := DefaultConfig()
	decoder := yaml.NewDecoder(strings.NewReader(string(data)))
	decoder.KnownFields(true)

	if err := decoder.Decode(&cfg); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("parse config %q: %w", path, err)
	}

	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("parse config %q: multiple YAML documents are not supported", path)
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, fmt.Errorf("invalid config %q: %w", path, err)
	}

	return cfg, nil
}

// Validate checks required configuration fields.
func (c Config) Validate() error {
	if strings.TrimSpace(c.App.Name) == "" {
		return errors.New("app.name must not be empty")
	}
	if strings.TrimSpace(c.App.Version) == "" {
		return errors.New("app.version must not be empty")
	}
	if strings.TrimSpace(c.App.Environment) == "" {
		return errors.New("app.environment must not be empty")
	}
	if strings.TrimSpace(c.Screenshot.Hotkey) == "" {
		return errors.New("screenshot.hotkey must not be empty")
	}

	baseURL, err := url.Parse(strings.TrimSpace(c.DeepSeek.BaseURL))
	if err != nil || (baseURL.Scheme != "http" && baseURL.Scheme != "https") || baseURL.Host == "" {
		return errors.New("deepseek.base_url must be a valid http(s) URL")
	}
	if strings.TrimSpace(c.DeepSeek.Model) == "" {
		return errors.New("deepseek.model must not be empty")
	}
	if c.DeepSeek.TimeoutSeconds <= 0 {
		return errors.New("deepseek.timeout_seconds must be greater than 0")
	}

	if raw := strings.TrimSpace(c.Feishu.BitableURL); raw != "" {
		parsed, err := url.Parse(raw)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return errors.New("feishu.bitable_url must be a valid http(s) URL")
		}
	}

	return nil
}
