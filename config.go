package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	configEnvVar   = "MHXY_CONFIG"
	configFileName = "config.yaml"
)

// Config is the root runtime configuration loaded from config.yaml.
// It may contain secrets and must never be returned to the frontend or logged.
type Config struct {
	App     AppConfig     `yaml:"app"`
	Secrets SecretsConfig `yaml:"secrets"`
}

// AppConfig holds metadata for the running application.
type AppConfig struct {
	Name        string `yaml:"name"`
	Version     string `yaml:"version"`
	Description string `yaml:"description"`
	Environment string `yaml:"environment"`
}

// SecretsConfig holds local-only credentials. Fields are empty by default.
type SecretsConfig struct {
	APIKey    string `yaml:"api_key"`
	APISecret string `yaml:"api_secret"`
}

// DefaultConfig returns the built-in defaults used when no config file exists.
func DefaultConfig() Config {
	return Config{
		App: AppConfig{
			Name:        "mhxy",
			Version:     "0.1.0",
			Description: "mhxy desktop client",
			Environment: "development",
		},
	}
}

// LoadConfig loads the global runtime configuration.
//
// MHXY_CONFIG takes precedence and must point to an existing file. Otherwise the
// search order is: working directory, executable directory, executable parent
// directory, then the user configuration directory. If no file is found the
// built-in defaults are returned.
func LoadConfig() (Config, error) {
	if path := strings.TrimSpace(os.Getenv(configEnvVar)); path != "" {
		return loadConfigFile(path)
	}

	return loadConfigFromPaths(configSearchPaths())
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
	for _, path := range paths {
		info, err := os.Stat(path)
		if err == nil && !info.IsDir() {
			return loadConfigFile(path)
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return Config{}, fmt.Errorf("inspect config %q: %w", path, err)
		}
	}

	return DefaultConfig(), nil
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

	return nil
}
