package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shia404/mhxy/internal/history"
)

func TestSyncOverviewDoesNotExposeSecrets(t *testing.T) {
	store, err := history.Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatalf("history.Open() error = %v", err)
	}
	defer store.Close()

	cfg := DefaultConfig()
	cfg.Screenshot.Hotkey = "Ctrl+Shift+S"
	cfg.DeepSeek.Model = "deepseek-flash"
	cfg.Feishu.AppID = "cli_test"
	cfg.Feishu.BitableURL = "https://example.feishu.cn/wiki/test"
	cfg.Secrets.DeepSeekAPIKey = "secret-deepseek-value"
	cfg.Secrets.FeishuAppSecret = "secret-feishu-value"

	service := NewSyncService(store, cfg, filepath.Join(t.TempDir(), "config.yaml"))
	service.setHotkeyStatus(true, nil)

	overview := service.GetOverview()
	if !overview.HotkeyRegistered || overview.Hotkey != "Ctrl+Shift+S" {
		t.Errorf("Hotkey status = %+v", overview)
	}
	if !overview.DeepSeekConfigured || !overview.FeishuConfigured {
		t.Errorf("Configured flags = deepseek:%v feishu:%v, want true/true", overview.DeepSeekConfigured, overview.FeishuConfigured)
	}
	if overview.BitableURL != "https://example.feishu.cn/wiki/test" {
		t.Errorf("BitableURL = %q, want configured Bitable URL", overview.BitableURL)
	}
	if overview.HistoryDBPath != store.Path() {
		t.Errorf("HistoryDBPath = %q, want %q", overview.HistoryDBPath, store.Path())
	}

	encoded, err := json.Marshal(overview)
	if err != nil {
		t.Fatalf("json.Marshal(overview) error = %v", err)
	}
	text := string(encoded)
	if strings.Contains(text, "secret-deepseek-value") || strings.Contains(text, "secret-feishu-value") {
		t.Fatalf("overview JSON leaked a secret: %s", text)
	}
}

func TestSyncHistoryConversion(t *testing.T) {
	store, err := history.Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatalf("history.Open() error = %v", err)
	}
	defer store.Close()

	if err := store.CreateBatch(history.Batch{
		ID:          "batch-1",
		CapturedAt:  "2026-12-22 21:30:00",
		Status:      history.StatusProcessing,
		WindowTitle: "梦幻西游",
	}); err != nil {
		t.Fatalf("CreateBatch() error = %v", err)
	}
	if err := store.SetBatchServer("batch-1", "畅玩服-梦幻西游"); err != nil {
		t.Fatalf("SetBatchServer() error = %v", err)
	}
	if _, err := store.SaveRecognition("batch-1", []history.Item{
		{Position: 1, StallType: "normal", StallName: "摊位A", ItemName: "制造指南书", Detail: "头盔", Level: 70, Price: 120000, RawPrice: "12万"},
	}, 1, "提示"); err != nil {
		t.Fatalf("SaveRecognition() error = %v", err)
	}

	service := NewSyncService(store, DefaultConfig(), filepath.Join(t.TempDir(), "config.yaml"))
	views, err := service.GetHistory()
	if err != nil {
		t.Fatalf("GetHistory() error = %v", err)
	}
	if len(views) != 1 {
		t.Fatalf("GetHistory() len = %d, want 1", len(views))
	}
	view := views[0]
	if view.ID != "batch-1" || view.Status != string(history.StatusUploading) || len(view.Items) != 1 {
		t.Errorf("view = %+v", view)
	}
	if view.Server != "畅玩服-梦幻西游" || view.TargetSheet != "畅玩服-梦幻西游" {
		t.Errorf("view server/target = %q/%q", view.Server, view.TargetSheet)
	}
	item := view.Items[0]
	if item.StallType != "normal" || item.ItemName != "制造指南书" || item.Detail != "头盔" || item.Level != 70 || item.Price != 120000 || item.StallName != "摊位A" {
		t.Errorf("item = %+v", item)
	}
}

func TestSyncOverviewHotkeyFailure(t *testing.T) {
	cfg := DefaultConfig()
	service := NewSyncService(nil, cfg, filepath.Join(t.TempDir(), "config.yaml"))
	service.setHotkeyStatus(false, errTestHotkey)
	overview := service.GetOverview()
	if overview.HotkeyRegistered || overview.HotkeyError == "" {
		t.Errorf("overview = %+v, want hotkey failure recorded", overview)
	}
}

var errTestHotkey = &testError{"shortcut already registered"}

type testError struct{ msg string }

func (e *testError) Error() string { return e.msg }
