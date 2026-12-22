package history

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	store, err := Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestBatchLifecycle(t *testing.T) {
	store := openTestStore(t)

	if err := store.CreateBatch(Batch{
		ID:          "batch-1",
		CapturedAt:  "2026-12-22 21:00:00",
		Status:      StatusProcessing,
		WindowTitle: "梦幻西游",
		Server:      "畅玩服-梦幻西游",
		TargetSheet: "畅玩服-梦幻西游",
	}); err != nil {
		t.Fatalf("CreateBatch() error = %v", err)
	}

	items := []Item{
		{Position: 1, StallType: "normal", StallName: "摊位A", ItemName: "制造指南书", Detail: "头盔", Level: 70, Price: 120000, RawPrice: "12万"},
		{Position: 2, StallType: "buying", StallName: "摊位B", ItemName: "定魂珠", Detail: "", Level: 70, Price: 90000, RawPrice: "90000"},
	}
	saved, err := store.SaveRecognition("batch-1", items, 2, "warning one")
	if err != nil {
		t.Fatalf("SaveRecognition() error = %v", err)
	}
	if !saved {
		t.Fatal("SaveRecognition() = false, want true")
	}

	batch, err := store.GetBatch("batch-1")
	if err != nil {
		t.Fatalf("GetBatch() error = %v", err)
	}
	if batch.Status != StatusUploading {
		t.Errorf("Status = %q, want %q", batch.Status, StatusUploading)
	}
	if batch.ItemCount != 2 || batch.StallCount != 2 || batch.AttemptCount != 1 {
		t.Errorf("counts = item %d stall %d attempt %d, want 2/2/1", batch.ItemCount, batch.StallCount, batch.AttemptCount)
	}
	if batch.Warnings != "warning one" {
		t.Errorf("Warnings = %q, want %q", batch.Warnings, "warning one")
	}
	if batch.Server != "畅玩服-梦幻西游" || batch.TargetSheet != "畅玩服-梦幻西游" {
		t.Errorf("server/target = %q/%q, want 畅玩服-梦幻西游", batch.Server, batch.TargetSheet)
	}
	if err := store.SetBatchServer("batch-1", "测试服-新"); err != nil {
		t.Fatalf("SetBatchServer() error = %v", err)
	}
	if batch, _ := store.GetBatch("batch-1"); batch.Server != "测试服-新" || batch.TargetSheet != "测试服-新" {
		t.Errorf("after SetBatchServer = %q/%q", batch.Server, batch.TargetSheet)
	}
	if err := store.SetBatchServer("batch-1", "畅玩服-梦幻西游"); err != nil {
		t.Fatalf("SetBatchServer(restore) error = %v", err)
	}
	if len(batch.Items) != 2 || batch.Items[0].ItemName != "制造指南书" || batch.Items[0].Detail != "头盔" || batch.Items[1].StallType != "buying" || batch.Items[1].Detail != "" {
		t.Errorf("Items = %+v, want two stored items in order with details", batch.Items)
	}

	// Saving recognition again for an already uploading batch is not allowed.
	saved, err = store.SaveRecognition("batch-1", items, 2, "")
	if err != nil {
		t.Fatalf("second SaveRecognition() error = %v", err)
	}
	if saved {
		t.Fatal("second SaveRecognition() = true, want false")
	}

	if err := store.MarkSynced("batch-1", "tbl_upload:rec1,rec2"); err != nil {
		t.Fatalf("MarkSynced() error = %v", err)
	}
	batch, err = store.GetBatch("batch-1")
	if err != nil {
		t.Fatalf("GetBatch() error = %v", err)
	}
	if batch.Status != StatusSynced || batch.RemoteRange != "tbl_upload:rec1,rec2" || batch.CompletedAt == "" {
		t.Errorf("synced batch = %+v, want synced with range and completed time", batch)
	}
}

func TestOpenMigratesDetailColumn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	if _, err := db.Exec(`
CREATE TABLE sync_items (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	batch_id TEXT NOT NULL,
	position INTEGER NOT NULL,
	stall_type TEXT NOT NULL,
	stall_name TEXT NOT NULL DEFAULT '',
	item_name TEXT NOT NULL,
	level INTEGER NOT NULL,
	price INTEGER NOT NULL,
	raw_price TEXT NOT NULL DEFAULT ''
);`); err != nil {
		t.Fatalf("create legacy table error = %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close legacy db error = %v", err)
	}

	store, err := Open(path)
	if err != nil {
		t.Fatalf("Open(legacy) error = %v", err)
	}
	defer store.Close()
	if err := store.CreateBatch(Batch{ID: "legacy-1", CapturedAt: "2026-12-22 21:00:00", Status: StatusProcessing}); err != nil {
		t.Fatalf("CreateBatch() error = %v", err)
	}
	if _, err := store.SaveRecognition("legacy-1", []Item{
		{Position: 1, StallType: "normal", ItemName: "制造指南书", Detail: "项链", Level: 70, Price: 100000},
	}, 1, ""); err != nil {
		t.Fatalf("SaveRecognition() error = %v", err)
	}
	batch, err := store.GetBatch("legacy-1")
	if err != nil {
		t.Fatalf("GetBatch() error = %v", err)
	}
	if len(batch.Items) != 1 || batch.Items[0].Detail != "项链" {
		t.Errorf("migrated items = %+v, want detail preserved", batch.Items)
	}
}

func TestRetryTransitions(t *testing.T) {
	store := openTestStore(t)
	if err := store.CreateBatch(Batch{ID: "retry-1", CapturedAt: "2026-12-22 21:00:00", Status: StatusProcessing}); err != nil {
		t.Fatalf("CreateBatch() error = %v", err)
	}
	items := []Item{{Position: 1, StallType: "normal", ItemName: "金刚石", Level: 60, Price: 120000}}
	if _, err := store.SaveRecognition("retry-1", items, 1, ""); err != nil {
		t.Fatalf("SaveRecognition() error = %v", err)
	}
	if err := store.MarkFailed("retry-1", StatusUploadFailed, "network error"); err != nil {
		t.Fatalf("MarkFailed() error = %v", err)
	}

	// A synced batch cannot be retried; the failed batch can only be claimed once.
	claimed, err := store.MarkUploading("retry-1")
	if err != nil || !claimed {
		t.Fatalf("MarkUploading() = %v, %v; want true, nil", claimed, err)
	}
	claimed, err = store.MarkUploading("retry-1")
	if err != nil {
		t.Fatalf("second MarkUploading() error = %v", err)
	}
	if claimed {
		t.Fatal("second MarkUploading() = true, want false")
	}

	if err := store.MarkSynced("retry-1", "tbl_upload:rec3"); err != nil {
		t.Fatalf("MarkSynced() error = %v", err)
	}
	claimed, err = store.MarkUploading("retry-1")
	if err != nil {
		t.Fatalf("MarkUploading(synced) error = %v", err)
	}
	if claimed {
		t.Fatal("MarkUploading(synced) = true, want false")
	}

	batch, err := store.GetBatch("retry-1")
	if err != nil {
		t.Fatalf("GetBatch() error = %v", err)
	}
	if batch.AttemptCount != 2 {
		t.Errorf("AttemptCount = %d, want 2", batch.AttemptCount)
	}
}

func TestMarkNoItemsAndCaptureFailure(t *testing.T) {
	store := openTestStore(t)
	if err := store.CreateBatch(Batch{ID: "empty-1", Status: StatusProcessing}); err != nil {
		t.Fatalf("CreateBatch(empty) error = %v", err)
	}
	if err := store.MarkNoItems("empty-1", 0, "no stall visible"); err != nil {
		t.Fatalf("MarkNoItems() error = %v", err)
	}
	batch, err := store.GetBatch("empty-1")
	if err != nil {
		t.Fatalf("GetBatch(empty) error = %v", err)
	}
	if batch.Status != StatusNoItems || batch.ItemCount != 0 || batch.Warnings != "no stall visible" {
		t.Errorf("empty batch = %+v, want no_items with warning", batch)
	}

	if err := store.CreateBatch(Batch{ID: "capture-1", Status: StatusProcessing}); err != nil {
		t.Fatalf("CreateBatch(capture) error = %v", err)
	}
	if err := store.MarkFailed("capture-1", StatusCaptureFailed, "window minimized"); err != nil {
		t.Fatalf("MarkFailed(capture) error = %v", err)
	}
	batch, err = store.GetBatch("capture-1")
	if err != nil {
		t.Fatalf("GetBatch(capture) error = %v", err)
	}
	if batch.Status != StatusCaptureFailed || batch.ErrorMessage != "window minimized" {
		t.Errorf("capture batch = %+v, want capture_failed with message", batch)
	}
}

func TestListBatchesOrdersNewestFirstAndLimits(t *testing.T) {
	store := openTestStore(t)
	for _, batch := range []Batch{
		{ID: "b1", CapturedAt: "2026-12-22 21:00:01", Status: StatusProcessing},
		{ID: "b2", CapturedAt: "2026-12-22 21:00:03", Status: StatusProcessing},
		{ID: "b3", CapturedAt: "2026-12-22 21:00:02", Status: StatusProcessing},
	} {
		if err := store.CreateBatch(batch); err != nil {
			t.Fatalf("CreateBatch(%s) error = %v", batch.ID, err)
		}
	}

	batches, err := store.ListBatches(2)
	if err != nil {
		t.Fatalf("ListBatches() error = %v", err)
	}
	if len(batches) != 2 || batches[0].ID != "b2" || batches[1].ID != "b3" {
		t.Errorf("ListBatches(2) = %+v, want b2 then b3", batches)
	}
}

func TestOpenRecoversInterruptedBatches(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	store, err := Open(path)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if err := store.CreateBatch(Batch{ID: "interrupted-recognizing", Status: StatusProcessing}); err != nil {
		t.Fatalf("CreateBatch() error = %v", err)
	}
	if err := store.CreateBatch(Batch{ID: "interrupted-uploading", Status: StatusProcessing}); err != nil {
		t.Fatalf("CreateBatch() error = %v", err)
	}
	if _, err := store.SaveRecognition("interrupted-uploading", []Item{{Position: 1, StallType: "normal", ItemName: "金刚石", Level: 60, Price: 1}}, 1, ""); err != nil {
		t.Fatalf("SaveRecognition() error = %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	store, err = Open(path)
	if err != nil {
		t.Fatalf("reopen Open() error = %v", err)
	}
	defer store.Close()

	recognition, err := store.GetBatch("interrupted-recognizing")
	if err != nil {
		t.Fatalf("GetBatch(recognition) error = %v", err)
	}
	if recognition.Status != StatusRecognitionFailed || recognition.ErrorMessage == "" {
		t.Errorf("recognition batch = %+v, want recognition_failed with message", recognition)
	}
	uploading, err := store.GetBatch("interrupted-uploading")
	if err != nil {
		t.Fatalf("GetBatch(uploading) error = %v", err)
	}
	if uploading.Status != StatusUploadFailed || uploading.ErrorMessage == "" || len(uploading.Items) != 1 {
		t.Errorf("uploading batch = %+v, want upload_failed keeping items and message", uploading)
	}
}

func TestGetBatchNotFound(t *testing.T) {
	store := openTestStore(t)
	if _, err := store.GetBatch("missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetBatch(missing) error = %v, want ErrNotFound", err)
	}
}
