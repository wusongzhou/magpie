package model

import "time"

// Schedule represents a recurring cron job (feed_fetch_all, library_scan_all, cleanup_resources).
type Schedule struct {
	ID         uint       `gorm:"primaryKey" json:"id"`
	Name       string     `gorm:"type:text;not null" json:"name"`
	Kind       string     `gorm:"type:text;not null" json:"kind"`
	CronExpr   string     `gorm:"type:text;not null" json:"cronExpr"`
	Enabled    bool       `gorm:"not null;default:true" json:"enabled"`
	LastRunAt  *time.Time `json:"lastRunAt"`
	LastResult string     `gorm:"type:text;not null;default:''" json:"lastResult"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
}

func (Schedule) TableName() string {
	return "schedules"
}
