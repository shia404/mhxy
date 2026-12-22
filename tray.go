package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// setupMainWindowTray makes closing the main window hide it to the system tray,
// keeps a tray icon for restoring the window, and adds a right-click menu whose
// "退出" item actually terminates the process.
func setupMainWindowTray(app *application.App, mainWindow *application.WebviewWindow, tooltip string, icon []byte) {
	mainWindow.RegisterHook(events.Windows.WindowClosing, func(event *application.WindowEvent) {
		event.Cancel()
		mainWindow.Hide()
	})

	showWindow := func() {
		mainWindow.Show()
		mainWindow.Focus()
	}

	tray := app.SystemTray.New()
	tray.SetIcon(icon)
	tray.SetTooltip(tooltip)
	tray.OnClick(showWindow)

	menu := application.NewMenu()
	menu.Add("显示主窗口").OnClick(func(*application.Context) {
		showWindow()
	})
	menu.AddSeparator()
	menu.Add("退出").OnClick(func(*application.Context) {
		app.Quit()
	})
	tray.SetMenu(menu)
}
