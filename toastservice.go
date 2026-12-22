package main

import (
	"strings"
	"sync"
	"time"

	"github.com/shia404/mhxy/internal/syncer"
	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	toastWindowWidth  = 408
	toastWindowHeight = 148
	toastMargin       = 18
	toastAutoHide     = 3 * time.Second
)

func init() {
	application.RegisterEvent[ToastEvent]("toast:updated")
}

// ToastEvent is the state rendered by the bottom-right desktop toast window.
type ToastEvent struct {
	Visible   bool   `json:"visible"`
	Thumbnail string `json:"thumbnail"`
	Server    string `json:"server"`
	ItemCount int    `json:"itemCount"`
	Status    string `json:"status"`
	Message   string `json:"message"`
	Tone      string `json:"tone"`
}

// ToastService manages the frameless always-on-top screenshot notification
// window positioned at the bottom-right of the primary screen.
type ToastService struct {
	app    *application.App
	window *application.WebviewWindow
	width  int
	height int

	mu         sync.Mutex
	state      ToastEvent
	hideTimer  *time.Timer
	generation uint64
}

// NewToastService creates a ToastService.
func NewToastService() *ToastService {
	return &ToastService{
		width:  toastWindowWidth,
		height: toastWindowHeight,
	}
}

func (t *ToastService) bindApp(app *application.App) {
	t.app = app
}

func (t *ToastService) attachWindow(window *application.WebviewWindow, width, height int) {
	t.window = window
	if width > 0 {
		t.width = width
	}
	if height > 0 {
		t.height = height
	}
}

// GetState returns the latest toast state for the toast window frontend.
func (t *ToastService) GetState() ToastEvent {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.state
}

// updateFromSync updates the toast when a sync batch changes state.
func (t *ToastService) updateFromSync(event syncer.Event) {
	state := ToastEvent{
		Visible:   true,
		Thumbnail: event.Thumbnail,
		Server:    event.Server,
		ItemCount: event.ItemCount,
		Status:    event.Status,
		Message:   event.Message,
		Tone:      toastTone(event.Status),
	}

	t.mu.Lock()
	t.generation++
	gen := t.generation
	if t.hideTimer != nil {
		t.hideTimer.Stop()
		t.hideTimer = nil
	}
	t.state = state
	t.mu.Unlock()

	t.emit(state)
	t.showWindow()

	if isTerminalToastStatus(event.Status) {
		t.scheduleHide(gen, toastAutoHide)
	}
}

func (t *ToastService) scheduleHide(gen uint64, delay time.Duration) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.hideTimer = time.AfterFunc(delay, func() {
		t.mu.Lock()
		if t.generation != gen {
			t.mu.Unlock()
			return
		}
		state := t.state
		state.Visible = false
		t.state = state
		t.hideTimer = nil
		t.mu.Unlock()

		if t.window != nil {
			t.window.Hide()
		}
		t.emit(state)
	})
}

func (t *ToastService) showWindow() {
	if t.app == nil || t.window == nil {
		return
	}
	if screen := t.app.Screen.GetPrimary(); screen != nil {
		work := screen.WorkArea
		x := work.X + work.Width - t.width - toastMargin
		y := work.Y + work.Height - t.height - toastMargin
		t.window.SetPosition(x, y)
	}
	t.window.SetAlwaysOnTop(true)
	t.window.Show()
}

func (t *ToastService) emit(state ToastEvent) {
	if t.app == nil {
		return
	}
	t.app.Event.Emit("toast:updated", state)
}

func toastTone(status string) string {
	switch {
	case status == "synced":
		return "success"
	case strings.HasSuffix(status, "_failed"):
		return "danger"
	case status == "no_items":
		return "muted"
	default:
		return "info"
	}
}

func isTerminalToastStatus(status string) bool {
	switch status {
	case "synced", "upload_failed", "recognition_failed", "capture_failed", "no_items":
		return true
	default:
		return false
	}
}
