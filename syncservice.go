package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/shia404/mhxy/internal/history"
	"github.com/shia404/mhxy/internal/syncer"
	"github.com/wailsapp/wails/v3/pkg/application"
)

func init() {
	application.RegisterEvent[SyncUpdateEvent]("sync:updated")
	application.RegisterEvent[HotkeyUpdatedEvent]("hotkey:updated")
}

// HotkeyUpdatedEvent is emitted after the global capture shortcut changes.
type HotkeyUpdatedEvent struct {
	Hotkey string `json:"hotkey"`
}

// SyncUpdateEvent is emitted to the frontend whenever a sync batch changes state.
type SyncUpdateEvent struct {
	BatchID     string `json:"batchId"`
	Status      string `json:"status"`
	Message     string `json:"message"`
	ItemCount   int    `json:"itemCount"`
	Timestamp   string `json:"timestamp"`
	Server      string `json:"server"`
	TargetTable string `json:"targetTable"`
}

// SyncItemView is a recognized item exposed to the history page.
type SyncItemView struct {
	Position  int    `json:"position"`
	StallType string `json:"stallType"`
	StallName string `json:"stallName"`
	ItemName  string `json:"itemName"`
	Detail    string `json:"detail"`
	Level     int    `json:"level"`
	Price     int64  `json:"price"`
	RawPrice  string `json:"rawPrice"`
}

// SyncBatchView is one sync history batch exposed to the history page.
type SyncBatchView struct {
	ID           string         `json:"id"`
	CapturedAt   string         `json:"capturedAt"`
	CompletedAt  string         `json:"completedAt"`
	Status       string         `json:"status"`
	WindowTitle  string         `json:"windowTitle"`
	StallCount   int            `json:"stallCount"`
	ItemCount    int            `json:"itemCount"`
	Server       string         `json:"server"`
	TargetSheet  string         `json:"targetSheet"`
	RemoteRange  string         `json:"remoteRange"`
	ErrorMessage string         `json:"errorMessage"`
	Warnings     string         `json:"warnings"`
	AttemptCount int            `json:"attemptCount"`
	Items        []SyncItemView `json:"items"`
}

// SyncOverview describes non-secret integration and shortcut status.
type SyncOverview struct {
	Hotkey             string `json:"hotkey"`
	HotkeyRegistered   bool   `json:"hotkeyRegistered"`
	HotkeyError        string `json:"hotkeyError"`
	DeepSeekConfigured bool   `json:"deepSeekConfigured"`
	DeepSeekModel      string `json:"deepSeekModel"`
	FeishuConfigured   bool   `json:"feishuConfigured"`
	BitableURL         string `json:"bitableUrl"`
	HistoryDBPath      string `json:"historyDbPath"`
}

// SyncService exposes local sync history, retry operations and shortcut
// management to the frontend. It never exposes credentials or online
// Bitable record contents.
type SyncService struct {
	store      *history.Store
	cfg        Config
	configPath string
	syncer     *syncer.Syncer
	app        *application.App
	toast      *ToastService

	mu               sync.RWMutex
	hotkeyRegistered bool
	hotkeyError      string
	hotkeyOpMu       sync.Mutex

	closeOnce sync.Once
	closed    atomic.Bool
}

// NewSyncService creates the Wails sync service.
func NewSyncService(store *history.Store, cfg Config, configPath string) *SyncService {
	return &SyncService{store: store, cfg: cfg, configPath: configPath}
}

func (s *SyncService) attachSyncer(pipeline *syncer.Syncer) {
	s.syncer = pipeline
}

func (s *SyncService) bindApp(app *application.App) {
	s.app = app
}

func (s *SyncService) bindToast(toast *ToastService) {
	s.toast = toast
}

// publish forwards pipeline events to the frontend as a typed Wails event.
func (s *SyncService) publish(event syncer.Event) {
	if s.toast != nil {
		s.toast.updateFromSync(event)
	}
	if s.app == nil {
		return
	}
	s.app.Event.Emit("sync:updated", SyncUpdateEvent{
		BatchID:     event.BatchID,
		Status:      event.Status,
		Message:     event.Message,
		ItemCount:   event.ItemCount,
		Timestamp:   event.Timestamp,
		Server:      event.Server,
		TargetTable: event.TargetTable,
	})
}

func (s *SyncService) setHotkeyStatus(registered bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hotkeyRegistered = registered
	if err != nil {
		s.hotkeyError = err.Error()
		return
	}
	s.hotkeyError = ""
}

func (s *SyncService) handleAppError(err error) {
	if err == nil {
		return
	}
	if strings.Contains(strings.ToLower(err.Error()), "global shortcut") {
		s.setHotkeyStatus(false, errors.New("全局快捷键注册失败，可能已被其他程序占用，请在“系统设置”中修改快捷键"))
	}
}

func (s *SyncService) trigger() {
	if s.syncer != nil {
		s.syncer.Trigger()
	}
}

// registerInitialHotkey registers the configured shortcut before App.Run.
func (s *SyncService) registerInitialHotkey() {
	if s.app == nil {
		s.setHotkeyStatus(false, errors.New("应用快捷键服务未初始化"))
		return
	}
	if s.syncer == nil {
		s.setHotkeyStatus(false, errors.New("同步服务未初始化"))
		return
	}
	s.mu.RLock()
	hotkey := s.cfg.Screenshot.Hotkey
	s.mu.RUnlock()

	if err := s.app.GlobalShortcut.Register(hotkey, s.trigger); err != nil {
		log.Printf("register global shortcut %q failed: %v", hotkey, err)
		s.setHotkeyStatus(false, fmt.Errorf("全局快捷键 %q 注册失败，可能格式无效或已被其他程序占用；请在“系统设置”中修改快捷键", hotkey))
		return
	}
	s.setHotkeyStatus(true, nil)
}

func (s *SyncService) restoreHotkey(hotkey string, shouldRestore bool) bool {
	if !shouldRestore {
		return true
	}
	if err := s.app.GlobalShortcut.Register(hotkey, s.trigger); err != nil {
		log.Printf("restore previous hotkey %q failed: %v", hotkey, err)
		return false
	}
	return true
}

func (s *SyncService) emitHotkeyUpdated(hotkey string) {
	if s.app == nil {
		return
	}
	s.app.Event.Emit("hotkey:updated", HotkeyUpdatedEvent{Hotkey: hotkey})
}

// UpdateHotkey changes the global capture shortcut at runtime, persists it to
// config.yaml and keeps the previous shortcut working if registration or
// persistence fails.
func (s *SyncService) UpdateHotkey(newHotkey string) error {
	newHotkey = strings.TrimSpace(newHotkey)
	if newHotkey == "" {
		return errors.New("快捷键不能为空")
	}
	if len(newHotkey) > 80 {
		return errors.New("快捷键格式过长")
	}
	if s.closed.Load() {
		return errors.New("应用正在退出，无法修改快捷键")
	}
	if s.app == nil {
		return errors.New("应用快捷键服务未初始化")
	}
	if s.syncer == nil {
		return errors.New("同步服务未初始化")
	}

	s.hotkeyOpMu.Lock()
	defer s.hotkeyOpMu.Unlock()

	s.mu.RLock()
	oldHotkey := s.cfg.Screenshot.Hotkey
	oldRegistered := s.hotkeyRegistered
	s.mu.RUnlock()

	if newHotkey == oldHotkey && oldRegistered {
		return nil
	}

	if oldRegistered {
		if err := s.app.GlobalShortcut.Unregister(oldHotkey); err != nil {
			log.Printf("unregister previous hotkey %q failed: %v", oldHotkey, err)
		}
	}

	if err := s.app.GlobalShortcut.Register(newHotkey, s.trigger); err != nil {
		log.Printf("register new hotkey %q failed: %v", newHotkey, err)
		if s.restoreHotkey(oldHotkey, oldRegistered) {
			s.setHotkeyStatus(oldRegistered, nil)
		} else if oldRegistered {
			s.setHotkeyStatus(false, errors.New("快捷键修改失败，且原快捷键未能恢复，请在“系统设置”中重新设置"))
		} else {
			s.setHotkeyStatus(false, errors.New("全局快捷键未注册，请在“系统设置”中重新设置"))
		}
		return fmt.Errorf("无法注册快捷键 %q，可能格式无效或已被其他程序占用，请更换后重试", newHotkey)
	}

	if err := saveHotkey(s.configPath, newHotkey); err != nil {
		log.Printf("save hotkey to config failed: %v", err)
		if unregErr := s.app.GlobalShortcut.Unregister(newHotkey); unregErr != nil {
			log.Printf("unregister new hotkey %q after save failure: %v", newHotkey, unregErr)
		}
		if s.restoreHotkey(oldHotkey, oldRegistered) {
			s.setHotkeyStatus(oldRegistered, nil)
		} else {
			s.setHotkeyStatus(false, errors.New("快捷键保存失败，且原快捷键未能恢复，请在“系统设置”中重新设置"))
		}
		return fmt.Errorf("保存快捷键失败，已恢复原快捷键: %w", err)
	}

	s.mu.Lock()
	s.cfg.Screenshot.Hotkey = newHotkey
	s.hotkeyRegistered = true
	s.hotkeyError = ""
	s.mu.Unlock()

	s.emitHotkeyUpdated(newHotkey)
	return nil
}

func (s *SyncService) close() {
	s.closeOnce.Do(func() {
		s.closed.Store(true)
		if s.syncer != nil {
			s.syncer.Close()
		}
		if s.store != nil {
			_ = s.store.Close()
		}
	})
}

// ServiceShutdown is called by Wails during application shutdown.
func (s *SyncService) ServiceShutdown() error {
	s.close()
	return nil
}

// GetOverview returns non-secret sync configuration and shortcut status.
func (s *SyncService) GetOverview() SyncOverview {
	s.mu.RLock()
	hotkey := s.cfg.Screenshot.Hotkey
	registered := s.hotkeyRegistered
	hotkeyErr := s.hotkeyError
	s.mu.RUnlock()

	overview := SyncOverview{
		Hotkey:             hotkey,
		HotkeyRegistered:   registered,
		HotkeyError:        hotkeyErr,
		DeepSeekConfigured: s.cfg.DeepSeekConfigured(),
		DeepSeekModel:      s.cfg.DeepSeek.Model,
		FeishuConfigured:   s.cfg.FeishuConfigured(),
		BitableURL:         strings.TrimSpace(s.cfg.Feishu.BitableURL),
	}
	if s.store != nil {
		overview.HistoryDBPath = s.store.Path()
	}
	return overview
}

// GetHistory returns the latest local sync batches with recognized items.
func (s *SyncService) GetHistory() ([]SyncBatchView, error) {
	if s.store == nil {
		return nil, errors.New("本地同步历史未初始化")
	}
	batches, err := s.store.ListBatches(100)
	if err != nil {
		return nil, err
	}
	views := make([]SyncBatchView, 0, len(batches))
	for _, batch := range batches {
		views = append(views, toBatchView(batch))
	}
	return views, nil
}

// RetryUpload manually retries uploading a failed batch that already has
// recognized items. Synced batches and deleted online rows are never restored.
func (s *SyncService) RetryUpload(batchID string) error {
	if s.closed.Load() {
		return errors.New("应用正在退出，无法重试上传")
	}
	if s.syncer == nil {
		return errors.New("同步服务未初始化")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := s.syncer.RetryUpload(ctx, batchID); err != nil {
		log.Printf("retry upload %s failed: %v", batchID, err)
		return err
	}
	return nil
}

func toBatchView(batch history.Batch) SyncBatchView {
	items := make([]SyncItemView, 0, len(batch.Items))
	for _, item := range batch.Items {
		items = append(items, SyncItemView{
			Position:  item.Position,
			StallType: item.StallType,
			StallName: item.StallName,
			ItemName:  item.ItemName,
			Detail:    item.Detail,
			Level:     item.Level,
			Price:     item.Price,
			RawPrice:  item.RawPrice,
		})
	}
	return SyncBatchView{
		ID:           batch.ID,
		CapturedAt:   batch.CapturedAt,
		CompletedAt:  batch.CompletedAt,
		Status:       string(batch.Status),
		WindowTitle:  batch.WindowTitle,
		StallCount:   batch.StallCount,
		ItemCount:    batch.ItemCount,
		Server:       batch.Server,
		TargetSheet:  batch.TargetSheet,
		RemoteRange:  batch.RemoteRange,
		ErrorMessage: batch.ErrorMessage,
		Warnings:     batch.Warnings,
		AttemptCount: batch.AttemptCount,
		Items:        items,
	}
}
