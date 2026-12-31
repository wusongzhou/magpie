package model

import "time"

// Library represents a local media root directory with discovery and organization rules.
type Library struct {
	ID                uint      `gorm:"primaryKey" json:"id"`
	Name              string    `gorm:"type:text;not null" json:"name"`
	RootPath          string    `gorm:"type:text;not null;uniqueIndex" json:"rootPath"`
	Automation        string    `gorm:"type:text;not null;default:'scrape'" json:"automation"`
	AutoOrganize      bool      `gorm:"not null;default:false" json:"autoOrganize"`
	MoveMode          string    `gorm:"type:text;not null;default:'move'" json:"moveMode"`
	VideoTemplate     string    `gorm:"type:text;not null;default:'{actor}/{number}/{number}'"`
	LinkMode          string    `gorm:"type:text;not null;default:''" json:"linkMode"`
	LinkTemplate      string    `gorm:"type:text;not null;default:''" json:"linkTemplate"`
	WriteNFO          bool      `gorm:"not null;default:true" json:"writeNfo"`
	CopyResources     []string  `gorm:"serializer:json" json:"copyResources"`
	MinFileSize       int64     `gorm:"not null;default:0" json:"minFileSize"`
	BlacklistPatterns []string  `gorm:"serializer:json" json:"blacklistPatterns"`
	TrailerPattern    string    `gorm:"type:text;not null;default:''" json:"trailerPattern"`
	SubtitleExts      []string  `gorm:"serializer:json" json:"subtitleExts"`
	CreatedAt         time.Time `json:"createdAt"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

func (Library) TableName() string {
	return "libraries"
}
