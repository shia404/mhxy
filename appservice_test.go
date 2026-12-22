package main

import (
	"runtime"
	"testing"
)

func TestGetAppInfo(t *testing.T) {
	info := NewAppService().GetAppInfo()

	if info.Name != appName {
		t.Errorf("Name = %q, want %q", info.Name, appName)
	}
	if info.Version != appVersion {
		t.Errorf("Version = %q, want %q", info.Version, appVersion)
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
