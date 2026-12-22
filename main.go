package main

import (
	"context"
	"embed"
	"log"

	"github.com/shia404/mhxy/internal/deepseek"
	"github.com/shia404/mhxy/internal/feishu"
	"github.com/shia404/mhxy/internal/history"
	"github.com/shia404/mhxy/internal/screenshot"
	"github.com/shia404/mhxy/internal/syncer"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// The frontend build output is embedded into the Go binary.
//
//go:embed all:frontend/dist
var assets embed.FS

// The tray icon is embedded from the application icon.
//
//go:embed build/appicon.png
var trayIcon []byte

func main() {
	cfg, configPath, err := LoadConfigWithPath()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	store, err := history.Open(cfg.Storage.HistoryDB)
	if err != nil {
		log.Fatalf("open history db: %v", err)
	}

	deepSeekClient := deepseek.New(deepseek.Config{
		BaseURL: cfg.DeepSeek.BaseURL,
		Model:   cfg.DeepSeek.Model,
		APIKey:  cfg.Secrets.DeepSeekAPIKey,
		Timeout: cfg.DeepSeek.Timeout(),
	})
	feishuClient := feishu.New(feishu.Config{
		AppID:     cfg.Feishu.AppID,
		AppSecret: cfg.Secrets.FeishuAppSecret,
	})
	uploader := feishu.NewBatchUploader(feishuClient, cfg.Feishu.BitableURL)

	syncService := NewSyncService(store, cfg, configPath)
	toastService := NewToastService()
	pipeline := syncer.New(syncer.Options{
		Capture:    screenshot.CaptureForegroundWindow,
		Recognizer: deepSeekClient,
		Uploader:   uploader,
		Store:      store,
		Emit:       syncService.publish,
	})
	syncService.attachSyncer(pipeline)

	app := application.New(application.Options{
		Name:        cfg.App.Name,
		Description: cfg.App.Description,
		Services: []application.Service{
			application.NewService(NewAppService(cfg)),
			application.NewService(syncService),
			application.NewService(toastService),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		ErrorHandler: func(err error) {
			if err == nil {
				return
			}
			log.Printf("wails error: %v", err)
			syncService.handleAppError(err)
		},
		OnShutdown: func() {
			syncService.close()
		},
	})
	syncService.bindApp(app)
	syncService.bindToast(toastService)
	toastService.bindApp(app)

	mainWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            cfg.App.Name,
		Width:            1000,
		Height:           640,
		MinWidth:         720,
		MinHeight:        480,
		BackgroundColour: application.NewRGB(10, 14, 24),
		URL:              "/",
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
	})
	setupMainWindowTray(app, mainWindow, cfg.App.Name, trayIcon)

	toastWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "toast",
		Title:            cfg.App.Name + " 同步提示",
		Width:            toastWindowWidth,
		Height:           toastWindowHeight,
		AlwaysOnTop:      true,
		Frameless:        true,
		DisableResize:    true,
		Hidden:           true,
		URL:              "/?toast=1",
		InitialPosition:  application.WindowXY,
		X:                100,
		Y:                100,
		BackgroundColour: application.NewRGB(15, 23, 42),
		Windows: application.WindowsWindow{
			HiddenOnTaskbar: true,
			// WS_EX_CONTROLPARENT | WS_EX_TOPMOST | WS_EX_TOOLWINDOW | WS_EX_NOACTIVATE
			ExStyle: 0x08010088,
		},
	})
	toastService.attachWindow(toastWindow, toastWindowWidth, toastWindowHeight)

	pipeline.Start(context.Background())
	syncService.registerInitialHotkey()

	if err := app.Run(); err != nil {
		syncService.close()
		log.Fatal(err)
	}
	syncService.close()
}
