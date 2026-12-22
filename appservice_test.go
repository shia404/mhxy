package main

import (
	"runtime"
	"testing"
)

func TestGetAppInfoUsesConfig(t *testing.T) {
	cfg := DefaultConfig()
	cfg.App.Name = "custom-app"
	cfg.App.Version = "9.9.9"
	cfg.App.Environment = "staging"
	cfg.Secrets.DeepSeekAPIKey = "must-not-leak"

	info := NewAppService(cfg).GetAppInfo()

	if info.Name != "custom-app" {
		t.Errorf("Name = %q, want %q", info.Name, "custom-app")
	}
	if info.Version != "9.9.9" {
		t.Errorf("Version = %q, want %q", info.Version, "9.9.9")
	}
	if info.Environment != "staging" {
		t.Errorf("Environment = %q, want %q", info.Environment, "staging")
	}
	if info.GoVersion != runtime.Version() {
		t.Errorf("GoVersion = %q, want %q", info.GoVersion, runtime.Version())
	}
	if info.OS != runtime.GOOS {
		t.Errorf("OS = %q, want %q", info.OS, runtime.GOOS)
	}
	if info.Arch != runtime.GOARCH {
		t.Errorf("Arch = %q, want %q", info.Arch, runtime.GOARCH)
	}
	if info.WailsVersion == "" {
		t.Error("WailsVersion is empty")
	}
}
