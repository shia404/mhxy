package syncer

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/shia404/mhxy/internal/deepseek"
	"github.com/shia404/mhxy/internal/history"
	"github.com/shia404/mhxy/internal/screenshot"
	"github.com/shia404/mhxy/internal/thumbnail"
)

// Recognizer extracts stall data from a screenshot.
type Recognizer interface {
	RecognizeStall(ctx context.Context, imagePNG []byte) (deepseek.Result, error)
}

// Uploader upserts items into the Bitable table matching the recognized server.
type Uploader interface {
	AppendBatch(ctx context.Context, batchID, capturedAt, server string, items []history.Item) (string, error)
}

// CaptureFunc captures the current foreground window.
type CaptureFunc func() (screenshot.Result, error)

// Event is emitted whenever a batch changes state.
type Event struct {
	BatchID     string `json:"batchId"`
	Status      string `json:"status"`
	Message     string `json:"message"`
	ItemCount   int    `json:"itemCount"`
	Timestamp   string `json:"timestamp"`
	Server      string `json:"server"`
	TargetTable string `json:"targetTable"`
	Thumbnail   string `json:"thumbnail,omitempty"`
}

// Options configures a Syncer.
type Options struct {
	Capture    CaptureFunc
	Recognizer Recognizer
	Uploader   Uploader
	Store      *history.Store
	Emit       func(Event)
	Now        func() time.Time
	QueueSize  int
}

type captureJob struct {
	capturedAt time.Time
	result     screenshot.Result
	captureErr error
}

// Syncer runs the capture -> recognize -> append pipeline and records history.
type Syncer struct {
	capture    CaptureFunc
	recognizer Recognizer
	uploader   Uploader
	store      *history.Store
	emit       func(Event)
	now        func() time.Time
	queue      chan captureJob

	ctx       context.Context
	cancel    context.CancelFunc
	wg        sync.WaitGroup
	startOnce sync.Once
	closeOnce sync.Once
	started   atomic.Bool
	closed    atomic.Bool
}

// New creates a Syncer. Call Start before Trigger.
func New(opts Options) *Syncer {
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	queueSize := opts.QueueSize
	if queueSize <= 0 {
		queueSize = 16
	}
	return &Syncer{
		capture:    opts.Capture,
		recognizer: opts.Recognizer,
		uploader:   opts.Uploader,
		store:      opts.Store,
		emit:       opts.Emit,
		now:        now,
		queue:      make(chan captureJob, queueSize),
	}
}

// Start launches the background worker.
func (s *Syncer) Start(parent context.Context) {
	s.startOnce.Do(func() {
		if parent == nil {
			parent = context.Background()
		}
		s.ctx, s.cancel = context.WithCancel(parent)
		s.started.Store(true)
		s.wg.Add(1)
		go s.worker()
	})
}

// Close cancels in-flight work and waits for the worker to exit. It is safe to
// call multiple times.
func (s *Syncer) Close() {
	s.closeOnce.Do(func() {
		s.closed.Store(true)
		if s.cancel != nil {
			s.cancel()
		}
		if s.started.Load() {
			s.wg.Wait()
		}
	})
}

// Trigger captures the foreground window immediately and queues the image for
// background recognition and upload. It is safe to call from the global
// shortcut goroutine.
func (s *Syncer) Trigger() {
	if !s.started.Load() || s.closed.Load() {
		return
	}
	var result screenshot.Result
	var err error
	if s.capture == nil {
		err = errors.New("截图功能未初始化")
	} else {
		result, err = s.capture()
	}

	job := captureJob{capturedAt: s.now(), result: result, captureErr: err}
	select {
	case s.queue <- job:
	default:
		batchID := newBatchID(job.capturedAt)
		msg := "处理队列已满，请稍后重试"
		batch := history.Batch{
			ID:           batchID,
			CapturedAt:   job.capturedAt.Format(history.TimeLayout),
			CompletedAt:  s.now().Format(history.TimeLayout),
			Status:       history.StatusCaptureFailed,
			ErrorMessage: msg,
		}
		if storeErr := s.store.CreateBatch(batch); storeErr != nil {
			log.Printf("sync queue full and failed to record batch: %v", storeErr)
			return
		}
		s.emitEvent(batchID, history.StatusCaptureFailed, msg, 0, "", "", "")
	}
}

func (s *Syncer) worker() {
	defer s.wg.Done()
	for {
		select {
		case <-s.ctx.Done():
			return
		case job := <-s.queue:
			if s.ctx.Err() != nil {
				return
			}
			s.processJob(s.ctx, job)
		}
	}
}

func (s *Syncer) processJob(ctx context.Context, job captureJob) {
	batchID := newBatchID(job.capturedAt)
	capturedAt := job.capturedAt.Format(history.TimeLayout)

	batch := history.Batch{
		ID:         batchID,
		CapturedAt: capturedAt,
		Status:     history.StatusProcessing,
	}

	if job.captureErr != nil {
		message := job.captureErr.Error()
		batch.Status = history.StatusCaptureFailed
		batch.CompletedAt = s.now().Format(history.TimeLayout)
		batch.ErrorMessage = message
		if err := s.store.CreateBatch(batch); err != nil {
			log.Printf("record capture failure: %v", err)
			return
		}
		s.emitEvent(batchID, history.StatusCaptureFailed, "截图失败："+shortMessage(message, 120), 0, "", "", "")
		return
	}

	batch.WindowTitle = job.result.WindowTitle
	if err := s.store.CreateBatch(batch); err != nil {
		log.Printf("record processing batch: %v", err)
		s.emitEvent(batchID, history.StatusCaptureFailed, "无法写入本地同步记录", 0, "", "", "")
		return
	}
	thumb := ""
	if dataURL, err := thumbnail.DataURL(job.result.PNG, 320, 200); err == nil {
		thumb = dataURL
	} else {
		log.Printf("create thumbnail failed: %v", err)
	}
	s.emitEvent(batchID, history.StatusProcessing, "已截取窗口，正在识别摊位信息…", 0, "", "", thumb)

	if s.recognizer == nil {
		s.failBatch(batchID, history.StatusRecognitionFailed, "识别服务未初始化", 0, "", "", thumb)
		return
	}
	recognition, err := s.recognizer.RecognizeStall(ctx, job.result.PNG)
	if err != nil {
		s.failBatch(batchID, history.StatusRecognitionFailed, err.Error(), 0, "", "", thumb)
		return
	}
	server := strings.TrimSpace(recognition.Server)
	if server == "" {
		s.failBatch(batchID, history.StatusRecognitionFailed, "未识别到区服，无法确定目标数据表", 0, "", "", thumb)
		return
	}
	if err := s.store.SetBatchServer(batchID, server); err != nil {
		log.Printf("set batch server: %v", err)
	}
	targetTable := server

	items, duplicateCount := flattenResult(recognition)
	stallCount := len(recognition.Stalls)
	warnings := strings.Join(recognition.Warnings, "\n")
	if duplicateCount > 0 {
		dupWarning := fmt.Sprintf("已合并 %d 条重复识别项（相同摊位类型、物品名称、物品详情、等级和金额）", duplicateCount)
		if warnings == "" {
			warnings = dupWarning
		} else {
			warnings += "\n" + dupWarning
		}
	}
	if len(items) == 0 {
		if err := s.store.MarkNoItems(batchID, stallCount, warnings); err != nil {
			log.Printf("mark no items: %v", err)
			return
		}
		s.emitEvent(batchID, history.StatusNoItems, "未识别到摊位物品，未上传到飞书", 0, server, targetTable, thumb)
		return
	}

	saved, err := s.store.SaveRecognition(batchID, items, stallCount, warnings)
	if err != nil {
		log.Printf("save recognition: %v", err)
		s.failBatch(batchID, history.StatusUploadFailed, "保存识别结果失败："+err.Error(), 0, server, targetTable, thumb)
		return
	}
	if !saved {
		log.Printf("batch %s is no longer in processing state", batchID)
		return
	}
	s.emitEvent(batchID, history.StatusUploading, fmt.Sprintf("正在上传 %d 条物品到飞书…", len(items)), len(items), server, targetTable, thumb)

	if s.uploader == nil {
		s.failBatch(batchID, history.StatusUploadFailed, "飞书上传服务未初始化", len(items), server, targetTable, thumb)
		return
	}
	remoteRange, err := s.uploader.AppendBatch(ctx, batchID, capturedAt, server, items)
	if err != nil {
		s.failBatch(batchID, history.StatusUploadFailed, err.Error(), len(items), server, targetTable, thumb)
		return
	}
	if err := s.store.MarkSynced(batchID, remoteRange); err != nil {
		log.Printf("mark synced: %v", err)
		return
	}
	s.emitEvent(batchID, history.StatusSynced, fmt.Sprintf("同步完成，已上传 %d 条物品", len(items)), len(items), server, targetTable, thumb)
}

func (s *Syncer) failBatch(batchID string, status history.Status, errMsg string, itemCount int, server, targetTable, thumb string) {
	if err := s.store.MarkFailed(batchID, status, errMsg); err != nil {
		log.Printf("mark batch %s failed: %v", batchID, err)
	}
	label := "处理失败"
	switch status {
	case history.StatusRecognitionFailed:
		label = "识别失败"
	case history.StatusUploadFailed:
		label = "飞书上传失败"
	}
	s.emitEvent(batchID, status, label+"："+shortMessage(errMsg, 120), itemCount, server, targetTable, thumb)
}

// RetryUpload manually retries uploading a failed batch into its server table.
func (s *Syncer) RetryUpload(parent context.Context, batchID string) error {
	batchID = strings.TrimSpace(batchID)
	if batchID == "" {
		return errors.New("批次 ID 不能为空")
	}
	batch, err := s.store.GetBatch(batchID)
	if err != nil {
		if errors.Is(err, history.ErrNotFound) {
			return errors.New("未找到对应的同步记录")
		}
		return err
	}
	if batch.Status != history.StatusUploadFailed {
		return errors.New("只有上传失败的记录可以重试上传")
	}
	if len(batch.Items) == 0 {
		return errors.New("该记录没有可上传的识别数据")
	}
	server := strings.TrimSpace(batch.Server)
	if server == "" {
		return errors.New("该记录缺少区服信息，无法重试上传")
	}
	if s.uploader == nil {
		return errors.New("飞书上传服务未初始化")
	}

	claimed, err := s.store.MarkUploading(batchID)
	if err != nil {
		return err
	}
	if !claimed {
		return errors.New("该记录当前不可重试上传")
	}

	s.emitEvent(batchID, history.StatusUploading, fmt.Sprintf("正在重试上传 %d 条物品…", len(batch.Items)), len(batch.Items), server, server, "")

	ctx := parent
	if ctx == nil {
		if s.ctx != nil {
			ctx = s.ctx
		} else {
			ctx = context.Background()
		}
	}
	remoteRange, err := s.uploader.AppendBatch(ctx, batch.ID, batch.CapturedAt, server, batch.Items)
	if err != nil {
		if markErr := s.store.MarkFailed(batchID, history.StatusUploadFailed, err.Error()); markErr != nil {
			log.Printf("mark retry failure: %v", markErr)
		}
		s.emitEvent(batchID, history.StatusUploadFailed, "飞书上传失败："+shortMessage(err.Error(), 120), len(batch.Items), server, server, "")
		return fmt.Errorf("飞书上传失败：%w", err)
	}
	if err := s.store.MarkSynced(batchID, remoteRange); err != nil {
		return err
	}
	s.emitEvent(batchID, history.StatusSynced, fmt.Sprintf("重试成功，已上传 %d 条物品", len(batch.Items)), len(batch.Items), server, server, "")
	return nil
}

func (s *Syncer) emitEvent(batchID string, status history.Status, message string, itemCount int, server, targetTable, thumb string) {
	if s.emit == nil {
		return
	}
	s.emit(Event{
		BatchID:     batchID,
		Status:      string(status),
		Message:     message,
		ItemCount:   itemCount,
		Timestamp:   s.now().Format(history.TimeLayout),
		Server:      server,
		TargetTable: targetTable,
		Thumbnail:   thumb,
	})
}

// flattenResult converts recognized stalls into history items and drops exact
// duplicate rows inside the same screenshot (same stall type, item name,
// detail, level and amount). It returns the deduplicated items and the number
// of skipped duplicates.
func flattenResult(result deepseek.Result) ([]history.Item, int) {
	items := make([]history.Item, 0, result.ItemCount())
	seen := make(map[string]struct{}, result.ItemCount())
	duplicates := 0
	for _, stall := range result.Stalls {
		for _, item := range stall.Items {
			key := fmt.Sprintf("%s\x00%s\x00%s\x00%d\x00%d", stall.StallType, item.ItemName, item.Detail, item.Level, item.Price)
			if _, exists := seen[key]; exists {
				duplicates++
				continue
			}
			seen[key] = struct{}{}
			items = append(items, history.Item{
				Position:  len(items) + 1,
				StallType: stall.StallType,
				StallName: stall.StallName,
				ItemName:  item.ItemName,
				Detail:    item.Detail,
				Level:     item.Level,
				Price:     item.Price,
				RawPrice:  item.RawPrice,
			})
		}
	}
	return items, duplicates
}

func newBatchID(t time.Time) string {
	var random [3]byte
	if _, err := rand.Read(random[:]); err != nil {
		return fmt.Sprintf("%s-%06x", t.Format("20060102-150405"), t.Nanosecond()&0xffffff)
	}
	return t.Format("20060102-150405") + "-" + hex.EncodeToString(random[:])
}

func shortMessage(msg string, maxRunes int) string {
	msg = strings.Join(strings.Fields(strings.TrimSpace(msg)), " ")
	runes := []rune(msg)
	if len(runes) <= maxRunes {
		return msg
	}
	return string(runes[:maxRunes]) + "…"
}
