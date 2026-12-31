package app

import (
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"magpie/internal/core/scheduler"
	"magpie/internal/model"
)

type ScheduleItem struct {
	ID         uint   `json:"id"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	CronExpr   string `json:"cronExpr"`
	Enabled    bool   `json:"enabled"`
	LastRunAt  string `json:"lastRunAt"`
	LastResult string `json:"lastResult"`
	NextRunAt  string `json:"nextRunAt"`
}

type CreateScheduleRequest struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	CronExpr string `json:"cronExpr"`
	Enabled  bool   `json:"enabled"`
}

type ScheduleService struct {
	db    *gorm.DB
	sched *scheduler.Scheduler
}

func NewScheduleService(db *gorm.DB, sched *scheduler.Scheduler) *ScheduleService {
	return &ScheduleService{db: db, sched: sched}
}

func (s *ScheduleService) toItem(r model.Schedule) ScheduleItem {
	lastRun := ""
	if r.LastRunAt != nil {
		lastRun = r.LastRunAt.Format(time.RFC3339)
	}
	nextRun := ""
	if s.sched != nil && r.Enabled {
		if t := s.sched.NextRun(r.ID); !t.IsZero() {
			nextRun = t.Format(time.RFC3339)
		}
	}
	return ScheduleItem{
		ID:         r.ID,
		Name:       r.Name,
		Kind:       r.Kind,
		CronExpr:   r.CronExpr,
		Enabled:    r.Enabled,
		LastRunAt:  lastRun,
		LastResult: r.LastResult,
		NextRunAt:  nextRun,
	}
}

func (s *ScheduleService) List() ([]ScheduleItem, error) {
	var rows []model.Schedule
	if err := s.db.Order("id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]ScheduleItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, s.toItem(r))
	}
	return out, nil
}

func (s *ScheduleService) Create(req CreateScheduleRequest) (*ScheduleItem, error) {
	expr := strings.TrimSpace(req.CronExpr)
	if err := scheduler.ValidateCron(expr); err != nil {
		return nil, fmt.Errorf("无效的 Cron 表达式（需 5 段，如 0 3 * * *）: %w", err)
	}
	kind := strings.TrimSpace(req.Kind)
	switch kind {
	case scheduler.KindFeedFetchAll, scheduler.KindLibraryScanAll, scheduler.KindCleanupResources:
	default:
		return nil, fmt.Errorf("不支持的任务类型: %s", kind)
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = kind
	}

	row := model.Schedule{
		Name:     name,
		Kind:     kind,
		CronExpr: expr,
		Enabled:  req.Enabled,
	}
	if err := s.db.Create(&row).Error; err != nil {
		return nil, fmt.Errorf("创建定时任务失败: %w", err)
	}
	if s.sched != nil {
		_ = s.sched.Reload()
	}
	item := s.toItem(row)
	return &item, nil
}

func (s *ScheduleService) Toggle(id uint, enabled bool) (*ScheduleItem, error) {
	var row model.Schedule
	if err := s.db.First(&row, id).Error; err != nil {
		return nil, fmt.Errorf("未找到 ID=%d 的定时任务", id)
	}
	row.Enabled = enabled
	if err := s.db.Model(&row).Update("enabled", enabled).Error; err != nil {
		return nil, err
	}
	if s.sched != nil {
		_ = s.sched.Reload()
	}
	item := s.toItem(row)
	return &item, nil
}

func (s *ScheduleService) Delete(id uint) error {
	res := s.db.Delete(&model.Schedule{}, id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("未找到 ID=%d 的定时任务", id)
	}
	if s.sched != nil {
		_ = s.sched.Reload()
	}
	return nil
}

func (s *ScheduleService) RunNow(id uint) (string, error) {
	if s.sched == nil {
		return "", fmt.Errorf("调度器未初始化")
	}
	return s.sched.RunNow(id)
}
