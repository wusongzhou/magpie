package model

import "time"

// Resource stores locally downloaded or derived media assets keyed by URL/locator.
type Resource struct {
	ID        uint           `gorm:"primaryKey" json:"id"`
	URL       string         `gorm:"type:text;not null;uniqueIndex" json:"url"`
	LocalPath string         `gorm:"type:text;not null" json:"localPath"`
	MimeType  string         `gorm:"type:text;not null;default:''" json:"mimeType"`
	Size      int64          `gorm:"not null;default:0" json:"size"`
	SHA256    string         `gorm:"type:text;not null;default:''" json:"sha256"`
	Meta      map[string]any `gorm:"serializer:json" json:"meta"`
	CreatedAt time.Time      `json:"createdAt"`
}

func (Resource) TableName() string {
	return "resources"
}
