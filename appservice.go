package main

import (
	"runtime"
	"runtime/debug"
)

// AppInfo describes the running application and its Go backend.
type AppInfo struct {
	Name         string `json:"name"`
	Version      string `json:"version"`
	Environment  string `json:"environment"`
	GoVersion    string `json:"goVersion"`
	WailsVersion string `json:"wailsVersion"`
	OS           string `json:"os"`
	Arch         string `json:"arch"`
}

// AppService exposes application information to the frontend.
// It only receives the non-sensitive app metadata, never Config.Secrets.
type AppService struct {
	app AppConfig
}

// NewAppService creates the application service from the runtime configuration.
func NewAppService(cfg Config) *AppService {
	return &AppService{app: cfg.App}
}

// GetAppInfo returns metadata about the application and the Go runtime.
func (s *AppService) GetAppInfo() AppInfo {
	return AppInfo{
		Name:         s.app.Name,
		Version:      s.app.Version,
		Environment:  s.app.Environment,
		GoVersion:    runtime.Version(),
		WailsVersion: wailsVersion(),
		OS:           runtime.GOOS,
		Arch:         runtime.GOARCH,
	}
}

func wailsVersion() string {
	buildInfo, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}

	for _, dep := range buildInfo.Deps {
		if dep.Path == "github.com/wailsapp/wails/v3" {
			return dep.Version
		}
	}

	return ""
}
