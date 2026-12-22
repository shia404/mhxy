package syncer

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shia404/mhxy/internal/deepseek"
	"github.com/shia404/mhxy/internal/history"
	"github.com/shia404/mhxy/internal/screenshot"
)

type fakeRecognizer struct {
	mu      sync.Mutex
	calls   int
	lastPNG []byte
	result  deepseek.Result
	err     error
}

func (f *fakeRecognizer) RecognizeStall(_ context.Context, imagePNG []byte) (deepseek.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.lastPNG = append([]byte(nil), imagePNG...)
	return f.result, f.err
}

type fakeUploader struct {
	mu         sync.Mutex
	calls      int
	lastID     string
	lastTime   string
	lastServer string
	lastItem   []history.Item
	rangeVal   string
	err        error
}

func (f *fakeUploader) AppendBatch(_ context.Context, batchID, capturedAt, server string, items []history.Item) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.lastID = batchID
	f.lastTime = capturedAt
	f.lastServer = server
	f.lastItem = append([]history.Item(nil), items...)
	return f.rangeVal, f.err
}

type eventRecorder struct {
	mu     sync.Mutex
	events []Event
	ch     chan Event
}

func (r *eventRecorder) emit(event Event) {
	r.mu.Lock()
	r.events = append(r.events, event)
	r.mu.Unlock()
	if r.ch != nil {
		select {
		case r.ch <- event:
		default:
		}
	}
}

func (r *eventRecorder) statuses() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	result := make([]string, 0, len(r.events))
	for _, event := range r.events {
		result = append(result, event.Status)
	}
	return result
}

func newTestSyncer(t *testing.T, rec Recognizer, up Uploader) (*Syncer, *history.Store, *eventRecorder) {
	t.Helper()
	store, err := history.Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatalf("history.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	events := &eventRecorder{}
	s := New(Options{
		Recognizer: rec,
		Uploader:   up,
		Store:      store,
		Emit:       events.emit,
		Now:        func() time.Time { return time.Date(2026, 12, 22, 21, 30, 0, 0, time.Local) },
	})
	return s, store, events
}

func sampleResult() deepseek.Result {
	return deepseek.Result{
		Server: "畅玩服-梦幻西游",
		Stalls: []deepseek.Stall{
			{
				StallType: "normal",
				StallName: "摊位A",
				Items: []deepseek.Item{
					{ItemName: "金刚石", Level: 60, Price: 120000, RawPrice: "12万"},
					{ItemName: "制造指南书", Detail: "头盔", Level: 70, Price: 95000, RawPrice: "9.5万"},
				},
			},
			{
				StallType: "buying",
				Items:     []deepseek.Item{{ItemName: "夜光珠", Level: 80, Price: 80000, RawPrice: "80000"}},
			},
		},
		Warnings: []string{"截图左侧有遮挡"},
	}
}

func TestProcessJobSuccess(t *testing.T) {
	rec := &fakeRecognizer{result: sampleResult()}
	up := &fakeUploader{rangeVal: "sh_upload!A2:F4"}
	s, store, events := newTestSyncer(t, rec, up)

	s.processJob(context.Background(), captureJob{
		capturedAt: time.Date(2026, 12, 22, 21, 30, 0, 0, time.Local),
		result:     screenshot.Result{PNG: []byte("fake-png"), WindowTitle: "梦幻西游"},
	})

	batches, err := store.ListBatches(10)
	if err != nil || len(batches) != 1 {
		t.Fatalf("ListBatches() = %d batches, %v; want 1", len(batches), err)
	}
	batch := batches[0]
	if batch.Status != history.StatusSynced || batch.RemoteRange != "sh_upload!A2:F4" {
		t.Errorf("batch = %+v, want synced with range", batch)
	}
	if batch.Server != "畅玩服-梦幻西游" || batch.TargetSheet != "畅玩服-梦幻西游" {
		t.Errorf("batch server/target = %q/%q, want 畅玩服-梦幻西游", batch.Server, batch.TargetSheet)
	}
	if batch.WindowTitle != "梦幻西游" || batch.ItemCount != 3 || batch.StallCount != 2 || batch.AttemptCount != 1 {
		t.Errorf("batch metadata = %+v", batch)
	}
	if len(batch.Items) != 3 || batch.Items[0].ItemName != "金刚石" || batch.Items[1].Level != 70 || batch.Items[1].Detail != "头盔" || batch.Items[2].StallType != "buying" {
		t.Errorf("batch items = %+v", batch.Items)
	}
	if batch.Warnings != "截图左侧有遮挡" {
		t.Errorf("Warnings = %q", batch.Warnings)
	}
	if rec.calls != 1 || string(rec.lastPNG) != "fake-png" {
		t.Errorf("recognizer calls=%d png=%q", rec.calls, string(rec.lastPNG))
	}
	if up.calls != 1 || len(up.lastItem) != 3 || up.lastID != batch.ID || up.lastTime != "2026-12-22 21:30:00" || up.lastServer != "畅玩服-梦幻西游" {
		t.Errorf("uploader calls=%d id=%q time=%q server=%q items=%d", up.calls, up.lastID, up.lastTime, up.lastServer, len(up.lastItem))
	}

	got := events.statuses()
	want := []string{"processing", "uploading", "synced"}
	if len(got) != len(want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("event[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestProcessJobNoItemsDoesNotUpload(t *testing.T) {
	rec := &fakeRecognizer{result: deepseek.Result{Server: "畅玩服-梦幻西游", Warnings: []string{"不是摊位"}}}
	up := &fakeUploader{}
	s, store, events := newTestSyncer(t, rec, up)

	s.processJob(context.Background(), captureJob{
		capturedAt: time.Now(),
		result:     screenshot.Result{PNG: []byte("png"), WindowTitle: "窗口"},
	})

	batches, _ := store.ListBatches(10)
	if len(batches) != 1 || batches[0].Status != history.StatusNoItems || batches[0].ItemCount != 0 {
		t.Fatalf("batches = %+v, want one no_items batch", batches)
	}
	if up.calls != 0 {
		t.Errorf("uploader calls = %d, want 0", up.calls)
	}
	got := events.statuses()
	if len(got) != 2 || got[0] != "processing" || got[1] != "no_items" {
		t.Errorf("events = %v, want [processing no_items]", got)
	}
}

func TestProcessJobMissingServerFails(t *testing.T) {
	result := sampleResult()
	result.Server = ""
	rec := &fakeRecognizer{result: result}
	up := &fakeUploader{}
	s, store, events := newTestSyncer(t, rec, up)

	s.processJob(context.Background(), captureJob{capturedAt: time.Now(), result: screenshot.Result{PNG: []byte("png")}})
	batches, _ := store.ListBatches(10)
	if len(batches) != 1 || batches[0].Status != history.StatusRecognitionFailed || !strings.Contains(batches[0].ErrorMessage, "未识别到区服") {
		t.Fatalf("batches = %+v, want recognition_failed for missing server", batches)
	}
	if up.calls != 0 {
		t.Errorf("uploader calls = %d, want 0", up.calls)
	}
	got := events.statuses()
	if len(got) != 2 || got[1] != "recognition_failed" {
		t.Errorf("events = %v, want recognition_failed", got)
	}
}

func TestProcessJobRecognitionFailure(t *testing.T) {
	rec := &fakeRecognizer{err: errors.New("DeepSeek API 返回 HTTP 401: invalid api key")}
	up := &fakeUploader{}
	s, store, events := newTestSyncer(t, rec, up)

	s.processJob(context.Background(), captureJob{capturedAt: time.Now(), result: screenshot.Result{PNG: []byte("png")}})

	batches, _ := store.ListBatches(10)
	if len(batches) != 1 || batches[0].Status != history.StatusRecognitionFailed || batches[0].ErrorMessage == "" {
		t.Fatalf("batches = %+v, want recognition_failed with message", batches)
	}
	if up.calls != 0 {
		t.Errorf("uploader calls = %d, want 0", up.calls)
	}
	got := events.statuses()
	if len(got) != 2 || got[1] != "recognition_failed" {
		t.Errorf("events = %v", got)
	}
}

func TestUploadFailureThenManualRetryOnly(t *testing.T) {
	rec := &fakeRecognizer{result: sampleResult()}
	up := &fakeUploader{err: errors.New("feishu unavailable"), rangeVal: "sh_upload!A2:F4"}
	s, store, events := newTestSyncer(t, rec, up)

	s.processJob(context.Background(), captureJob{capturedAt: time.Now(), result: screenshot.Result{PNG: []byte("png")}})
	batches, _ := store.ListBatches(10)
	if len(batches) != 1 || batches[0].Status != history.StatusUploadFailed || len(batches[0].Items) != 3 {
		t.Fatalf("batches after failure = %+v", batches)
	}
	batchID := batches[0].ID
	if up.calls != 1 {
		t.Fatalf("uploader calls after failure = %d, want 1", up.calls)
	}

	// Retry succeeds now.
	up.mu.Lock()
	up.err = nil
	up.mu.Unlock()
	if err := s.RetryUpload(context.Background(), batchID); err != nil {
		t.Fatalf("RetryUpload() error = %v", err)
	}
	batch, err := store.GetBatch(batchID)
	if err != nil {
		t.Fatalf("GetBatch() error = %v", err)
	}
	if batch.Status != history.StatusSynced || batch.RemoteRange != "sh_upload!A2:F4" || batch.AttemptCount != 2 {
		t.Errorf("batch after retry = %+v", batch)
	}
	if up.calls != 2 {
		t.Errorf("uploader calls after retry = %d, want 2", up.calls)
	}

	// A synced batch can never be uploaded again, even manually.
	if err := s.RetryUpload(context.Background(), batchID); err == nil {
		t.Fatal("RetryUpload(synced) error = nil, want error")
	}
	if up.calls != 2 {
		t.Errorf("uploader calls after rejected retry = %d, want 2", up.calls)
	}
	got := events.statuses()
	want := []string{"processing", "uploading", "upload_failed", "uploading", "synced"}
	if len(got) != len(want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("event[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestRetryFailureKeepsUploadFailed(t *testing.T) {
	rec := &fakeRecognizer{result: sampleResult()}
	up := &fakeUploader{err: errors.New("first failure")}
	s, store, _ := newTestSyncer(t, rec, up)
	s.processJob(context.Background(), captureJob{capturedAt: time.Now(), result: screenshot.Result{PNG: []byte("png")}})
	batches, _ := store.ListBatches(10)
	id := batches[0].ID

	up.mu.Lock()
	up.err = errors.New("second failure")
	up.mu.Unlock()
	if err := s.RetryUpload(context.Background(), id); err == nil {
		t.Fatal("RetryUpload() error = nil, want error")
	}
	batch, _ := store.GetBatch(id)
	if batch.Status != history.StatusUploadFailed || batch.AttemptCount != 2 || len(batch.Items) != 3 {
		t.Errorf("batch = %+v, want upload_failed, 2 attempts, items kept", batch)
	}
}

func TestProcessJobCaptureFailure(t *testing.T) {
	rec := &fakeRecognizer{result: sampleResult()}
	up := &fakeUploader{}
	s, store, _ := newTestSyncer(t, rec, up)
	s.processJob(context.Background(), captureJob{capturedAt: time.Now(), captureErr: errors.New("前台窗口已最小化，无法截图")})

	batches, _ := store.ListBatches(10)
	if len(batches) != 1 || batches[0].Status != history.StatusCaptureFailed || batches[0].ErrorMessage != "前台窗口已最小化，无法截图" {
		t.Fatalf("batches = %+v, want capture_failed", batches)
	}
	if rec.calls != 0 || up.calls != 0 {
		t.Errorf("recognizer calls=%d uploader calls=%d, want 0/0", rec.calls, up.calls)
	}
}

func TestTriggerWorkerPipeline(t *testing.T) {
	rec := &fakeRecognizer{result: sampleResult()}
	up := &fakeUploader{rangeVal: "sh_upload!A2:F4"}
	s, store, _ := newTestSyncer(t, rec, up)
	eventCh := make(chan Event, 8)
	events := &eventRecorder{ch: eventCh}
	s.emit = events.emit
	s.capture = func() (screenshot.Result, error) {
		return screenshot.Result{PNG: []byte("captured"), Width: 800, Height: 600, WindowTitle: "梦幻西游"}, nil
	}
	s.Start(context.Background())
	defer s.Close()

	s.Trigger()

	deadline := time.After(3 * time.Second)
	for {
		select {
		case event := <-eventCh:
			if event.Status == string(history.StatusSynced) {
				if event.ItemCount != 3 || event.BatchID == "" {
					t.Errorf("synced event = %+v", event)
				}
				batches, _ := store.ListBatches(10)
				if len(batches) != 1 || batches[0].Status != history.StatusSynced {
					t.Errorf("batches = %+v, want one synced batch", batches)
				}
				return
			}
		case <-deadline:
			t.Fatalf("timed out waiting for synced event; events=%v", events.statuses())
		}
	}
}

func TestTriggerCaptureErrorRecorded(t *testing.T) {
	rec := &fakeRecognizer{result: sampleResult()}
	up := &fakeUploader{}
	s, store, _ := newTestSyncer(t, rec, up)
	eventCh := make(chan Event, 4)
	s.emit = (&eventRecorder{ch: eventCh}).emit
	s.capture = func() (screenshot.Result, error) {
		return screenshot.Result{}, errors.New("当前前台窗口是梦幻西游助手自身，请先切换到目标窗口再按快捷键")
	}
	s.Start(context.Background())
	defer s.Close()
	s.Trigger()

	select {
	case event := <-eventCh:
		if event.Status != string(history.StatusCaptureFailed) {
			t.Fatalf("event status = %q, want capture_failed", event.Status)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for capture failure event")
	}
	batches, _ := store.ListBatches(10)
	if len(batches) != 1 || batches[0].Status != history.StatusCaptureFailed {
		t.Errorf("batches = %+v, want capture_failed", batches)
	}
	if rec.calls != 0 || up.calls != 0 {
		t.Errorf("recognizer/uploader called on capture failure")
	}
}

func TestFlattenResultDeduplicatesExactItems(t *testing.T) {
	result := deepseek.Result{
		Stalls: []deepseek.Stall{
			{
				StallType: "normal",
				StallName: "摊位A",
				Items: []deepseek.Item{
					{ItemName: "上古锻造图策", Level: 115, Price: 799999, RawPrice: "79.9999万"},
					{ItemName: "上古锻造图策", Level: 115, Price: 799999, RawPrice: "79.9999万"},
					{ItemName: "上古锻造图策", Level: 115, Price: 299999, RawPrice: "29.9999万"},
					{ItemName: "制造指南书", Detail: "头盔", Level: 70, Price: 100000},
					{ItemName: "制造指南书", Detail: "项链", Level: 70, Price: 100000},
				},
			},
			{
				StallType: "normal",
				StallName: "摊位B",
				Items:     []deepseek.Item{{ItemName: "上古锻造图策", Level: 115, Price: 799999}},
			},
			{
				StallType: "buying",
				StallName: "摊位C",
				Items:     []deepseek.Item{{ItemName: "上古锻造图策", Level: 115, Price: 799999}},
			},
		},
	}
	items, duplicates := flattenResult(result)
	if duplicates != 2 {
		t.Errorf("duplicates = %d, want 2", duplicates)
	}
	if len(items) != 5 {
		t.Fatalf("len(items) = %d, want 5: %+v", len(items), items)
	}
	for i, item := range items {
		if item.Position != i+1 {
			t.Errorf("items[%d].Position = %d, want %d", i, item.Position, i+1)
		}
	}
	if items[0].Price != 799999 || items[1].Price != 299999 || items[2].Detail != "头盔" || items[3].Detail != "项链" || items[4].StallType != "buying" {
		t.Errorf("deduplicated items = %+v", items)
	}
}

func TestProcessJobMergesDuplicateRecognitionItems(t *testing.T) {
	result := sampleResult()
	result.Stalls[0].Items = append(result.Stalls[0].Items, result.Stalls[0].Items[0])
	rec := &fakeRecognizer{result: result}
	up := &fakeUploader{rangeVal: "tbl_prc:rec1"}
	s, store, _ := newTestSyncer(t, rec, up)

	s.processJob(context.Background(), captureJob{
		capturedAt: time.Date(2026, 12, 22, 21, 30, 0, 0, time.Local),
		result:     screenshot.Result{PNG: []byte("fake-png"), WindowTitle: "梦幻西游"},
	})
	if len(up.lastItem) != 3 || up.calls != 1 {
		t.Fatalf("uploaded items = %d calls=%d, want 3/1", len(up.lastItem), up.calls)
	}
	batches, err := store.ListBatches(10)
	if err != nil || len(batches) != 1 {
		t.Fatalf("ListBatches() = %d, %v", len(batches), err)
	}
	if batches[0].Items == nil || len(batches[0].Items) != 3 {
		t.Errorf("stored items = %+v, want 3", batches[0].Items)
	}
	if !strings.Contains(batches[0].Warnings, "已合并 1 条重复识别项") {
		t.Errorf("Warnings = %q, want duplicate merge notice", batches[0].Warnings)
	}
}
