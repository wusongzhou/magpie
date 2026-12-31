package app

import (
	"time"

	"gorm.io/gorm"

	"magpie/internal/core/task"
	"magpie/internal/model"
)

type TaskItem struct {
	ID        uint   `json:"id"`
	Kind      string `json:"kind"`
	Status    string `json:"status"`
	Progress  int    `json:"progress"`
	Message   string `json:"message"`
	Error     string `json:"error"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

func ToTaskItem(r model.Task) TaskItem {
	return TaskItem{
		ID:        r.ID,
		Kind:      r.Kind,
		Status:    r.Status,
		Progress:  r.Progress,
		Message:   r.Message,
		Error:     r.Error,
		CreatedAt: r.CreatedAt.Format(time.RFC3339),
		UpdatedAt: r.UpdatedAt.Format(time.RFC3339),
	}
}

type TaskService struct {
	db *gorm.DB
}

func NewTaskService(db *gorm.DB) *TaskService {
	return &TaskService{db: db}
}

func (s *TaskService) List(limit int) ([]TaskItem, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var rows []model.Task
	if err := s.db.Order("id DESC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	items := make([]TaskItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, ToTaskItem(r))
	}
	return items, nil
}

func (s *TaskService) ClearCompleted() error {
	return s.db.Where("status IN ?", []string{
		task.StatusSucceeded,
		task.StatusFailed,
		task.StatusCancelled,
	}).Delete(&model.Task{}).Error
}
