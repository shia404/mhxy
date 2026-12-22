package main

import (
	"runtime"
	"runtime/debug"
)

const (
	appName        = "mhxy"
	appVersion     = "0.1.0"
	appDescription = "mhxy desktop client"
)

// AppInfo describes the running application and its Go backend.
type AppInfo struct {
	Name         string `json:"name"`
	Version      string `json:"version"`
	GoVersion    string `json:"goVersion"`
	WailsVersion string `json:"wailsVersion"`
	OS           string `json:"os"`
	Arch         string `json:"arch"`
}

// AppService exposes application information to the frontend.
type AppService struct{}

// NewAppService creates the application service.
func NewAppService() *AppService {
	return &AppService{}
}

// GetAppInfo returns metadata about the application and the Go runtime.
func (s *AppService) GetAppInfo() AppInfo {
	return AppInfo{
		Name:         appName,
		Version:      appVersion,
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
