package scheduler

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/robfig/cron/v3"
	"gorm.io/gorm"

	"magpie/internal/model"
)

const (
	KindFeedFetchAll     = "feed_fetch_all"
	KindLibraryScanAll   = "library_scan_all"
	KindCleanupResources = "cleanup_resources"
)

type ActionFunc func(ctx context.Context) (string, error)

type Scheduler struct {
	db      *gorm.DB
	actions map[string]ActionFunc

	mu      sync.Mutex
	cron    *cron.Cron
	entries map[uint]cron.EntryID
	ctx     context.Context
}

func New(db *gorm.DB, actions map[string]ActionFunc) *Scheduler {
	if actions == nil {
		actions = map[string]ActionFunc{}
	}
	return &Scheduler{
		db:      db,
		actions: actions,
		entries: make(map[uint]cron.EntryID),
	}
}

// ValidateCron validates a standard 5-field cron expression (minute hour dom month dow).
func ValidateCron(expr string) error {
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
	_, err := parser.Parse(expr)
	return err
}

func (s *Scheduler) Start(ctx context.Context) error {
	s.mu.Lock()
	s.ctx = ctx
	s.cron = cron.New()
	s.cron.Start()
	s.mu.Unlock()

	return s.Reload()
}

func (s *Scheduler) Stop() {
	s.mu.Lock()
	c := s.cron
	s.cron = nil
	s.entries = make(map[uint]cron.EntryID)
	s.mu.Unlock()
	if c != nil {
		c.Stop()
	}
}

// Reload syncs all enabled model.Schedule records into the active cron runner.
func (s *Scheduler) Reload() error {
	var rows []model.Schedule
	if err := s.db.Find(&rows).Error; err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.cron == nil {
		return nil
	}
	for id, eid := range s.entries {
		s.cron.Remove(eid)
		delete(s.entries, id)
	}

	for _, row := range rows {
		if !row.Enabled {
			continue
		}
		schedID := row.ID
		eid, err := s.cron.AddFunc(row.CronExpr, func() {
			_, _ = s.RunNow(schedID)
		})
		if err != nil {
			continue
		}
		s.entries[schedID] = eid
	}
	return nil
}

// NextRun returns the next scheduled fire time for a schedule ID (or zero time if disabled).
func (s *Scheduler) NextRun(scheduleID uint) time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cron == nil {
		return time.Time{}
	}
	eid, ok := s.entries[scheduleID]
	if !ok {
		return time.Time{}
	}
	return s.cron.Entry(eid).Next
}

func (s *Scheduler) RunNow(scheduleID uint) (string, error) {
	var row model.Schedule
	if err := s.db.First(&row, scheduleID).Error; err != nil {
		return "", fmt.Errorf("未找到 ID=%d 的定时任务", scheduleID)
	}
	action, ok := s.actions[row.Kind]
	if !ok {
		return "", fmt.Errorf("不支持的定时任务类型: %s", row.Kind)
	}

	ctx := s.ctx
	if ctx == nil {
		ctx = context.Background()
	}

	result, err := action(ctx)
	now := time.Now()
	statusText := result
	if err != nil {
		statusText = "失败: " + err.Error()
	}
	_ = s.db.Model(&model.Schedule{}).Where("id = ?", row.ID).Updates(map[string]any{
		"last_run_at": &now,
		"last_result": statusText,
	}).Error
	return statusText, err
}
