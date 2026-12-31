package model

import "time"

// Library represents a local or remote (WebDAV/SMB) media root directory with discovery and organization rules.
type Library struct {
	ID                uint      `gorm:"primaryKey" json:"id"`
	Name              string    `gorm:"type:text;not null" json:"name"`
	SourceType        string    `gorm:"type:text;not null;default:'local'" json:"sourceType"`
	Endpoint          string    `gorm:"type:text;not null;default:''" json:"endpoint"`
	ShareName         string    `gorm:"type:text;not null;default:''" json:"shareName"`
	Username          string    `gorm:"type:text;not null;default:''" json:"username"`
	Password          string    `gorm:"type:text;not null;default:''" json:"password"`
	RootPath          string    `gorm:"type:text;not null;index" json:"rootPath"`
	OutputDir         string    `gorm:"type:text;not null;default:''" json:"outputDir"`
	StrmOutputDir     string    `gorm:"type:text;not null;default:''" json:"strmOutputDir"`
	Automation        string    `gorm:"type:text;not null;default:'scrape'" json:"automation"`
	AutoOrganize      bool      `gorm:"not null;default:false" json:"autoOrganize"`
	MoveMode          string    `gorm:"type:text;not null;default:'move'" json:"moveMode"`
	VideoTemplate     string    `gorm:"type:text;not null;default:'{actor}/{number}/{number}[-CD{cd?}][-{sub?}]'"`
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
