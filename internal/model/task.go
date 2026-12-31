package model

import "time"

// Task represents a persistent background job (scrape, scan, organize, cleanup).
type Task struct {
	ID        uint           `gorm:"primaryKey" json:"id"`
	Kind      string         `gorm:"type:text;not null;index" json:"kind"`
	Status    string         `gorm:"type:text;not null;default:'pending';index" json:"status"`
	Payload   map[string]any `gorm:"serializer:json" json:"payload"`
	Progress  int            `gorm:"not null;default:0" json:"progress"`
	Message   string         `gorm:"type:text;not null;default:''" json:"message"`
	Error     string         `gorm:"type:text;not null;default:''" json:"error"`
	CreatedAt time.Time      `json:"createdAt"`
	UpdatedAt time.Time      `json:"updatedAt"`
}

func (Task) TableName() string {
	return "tasks"
}
