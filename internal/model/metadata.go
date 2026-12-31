package model

import "time"

// Metadata represents the first-class video metadata entry keyed by case-insensitive Number.
type Metadata struct {
	ID            uint                      `gorm:"primaryKey" json:"id"`
	Number        string                    `gorm:"type:text;not null" json:"number"`
	ContentType   string                    `gorm:"type:text;not null;default:'censored';index" json:"contentType"`
	Title         string                    `gorm:"type:text;not null;default:''" json:"title"`
	OriginalTitle string                    `gorm:"type:text;not null;default:''" json:"originalTitle"`
	ReleaseDate   string                    `gorm:"type:text;not null;default:'';index" json:"releaseDate"`
	Runtime       int                       `gorm:"not null;default:0" json:"runtime"`
	Plot          string                    `gorm:"type:text;not null;default:''" json:"plot"`
	Studio        string                    `gorm:"type:text;not null;default:'';index" json:"studio"`
	Publisher     string                    `gorm:"type:text;not null;default:''" json:"publisher"`
	Series        string                    `gorm:"type:text;not null;default:''" json:"series"`
	Director      string                    `gorm:"type:text;not null;default:''" json:"director"`
	Actors        []string                  `gorm:"serializer:json" json:"actors"`
	ActorGenders  map[string]string         `gorm:"serializer:json" json:"actorGenders"`
	Tags          []string                  `gorm:"serializer:json" json:"tags"`
	PosterURLs    []string                  `gorm:"serializer:json" json:"posterUrls"`
	ThumbURLs     []string                  `gorm:"serializer:json" json:"thumbUrls"`
	Extrafanart   map[string][]string       `gorm:"serializer:json" json:"extrafanart"`
	Scores        map[string]float64        `gorm:"serializer:json" json:"scores"`
	FieldSources  map[string]string         `gorm:"serializer:json" json:"fieldSources"`
	LockedFields  []string                  `gorm:"serializer:json" json:"lockedFields"`
	Raw           map[string]map[string]any `gorm:"serializer:json" json:"raw"`
	CreatedAt     time.Time                 `json:"createdAt"`
	UpdatedAt     time.Time                 `json:"updatedAt"`
}

func (Metadata) TableName() string {
	return "metadata"
}

// MediaFile represents a physical video file index on disk, decoupled from Metadata.
type MediaFile struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	LibraryID  uint      `gorm:"not null;index" json:"libraryId"`
	MetadataID *uint     `gorm:"index" json:"metadataId"`
	Path       string    `gorm:"type:text;not null;uniqueIndex" json:"path"`
	PathKey    string    `gorm:"type:text;not null;index" json:"pathKey"`
	FileSize   int64     `gorm:"not null;default:0" json:"fileSize"`
	Mosaic     string    `gorm:"type:text;not null;default:''" json:"mosaic"`
	Definition string    `gorm:"type:text;not null;default:''" json:"definition"`
	HasSubName bool      `gorm:"not null;default:false" json:"hasSubName"`
	HasExtSub  bool      `gorm:"not null;default:false" json:"hasExtSub"`
	Status     string    `gorm:"type:text;not null;default:'pending';index" json:"status"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

func (MediaFile) TableName() string {
	return "media_files"
}
