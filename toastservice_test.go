package main

import (
	"testing"

	"github.com/shia404/mhxy/internal/syncer"
)

func TestToastToneAndTerminalStatuses(t *testing.T) {
	cases := map[string]string{
		"processing":         "info",
		"uploading":          "info",
		"synced":             "success",
		"upload_failed":      "danger",
		"recognition_failed": "danger",
		"no_items":           "muted",
	}
	for status, want := range cases {
		if got := toastTone(status); got != want {
			t.Errorf("toastTone(%q) = %q, want %q", status, got, want)
		}
	}
	for _, status := range []string{"synced", "upload_failed", "recognition_failed", "capture_failed", "no_items"} {
		if !isTerminalToastStatus(status) {
			t.Errorf("isTerminalToastStatus(%q) = false, want true", status)
		}
	}
	for _, status := range []string{"processing", "uploading"} {
		if isTerminalToastStatus(status) {
			t.Errorf("isTerminalToastStatus(%q) = true, want false", status)
		}
	}
}

func TestToastServiceStateUpdate(t *testing.T) {
	svc := NewToastService()
	svc.updateFromSync(syncer.Event{
		BatchID:   "batch-1",
		Status:    "uploading",
		Message:   "正在上传 3 条物品到飞书…",
		ItemCount: 3,
		Server:    "畅玩服-梦幻西游",
		Thumbnail: "data:image/jpeg;base64,abc",
	})
	state := svc.GetState()
	if !state.Visible || state.Server != "畅玩服-梦幻西游" || state.ItemCount != 3 ||
		state.Tone != "info" || state.Thumbnail == "" || state.Status != "uploading" {
		t.Errorf("toast state = %+v", state)
	}
}
