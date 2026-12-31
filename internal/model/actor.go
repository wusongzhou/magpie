package model

import "time"

// Actor represents a first-class performer entity.
type Actor struct {
	ID           uint                      `gorm:"primaryKey" json:"id"`
	Name         string                    `gorm:"type:text;not null;uniqueIndex" json:"name"`
	Gender       string                    `gorm:"type:text;not null;default:'unknown'" json:"gender"`
	Birthday     string                    `gorm:"type:text;not null;default:''" json:"birthday"`
	Overview     string                    `gorm:"type:text;not null;default:''" json:"overview"`
	ImageURLs    []string                  `gorm:"serializer:json" json:"imageUrls"`
	LockedFields []string                  `gorm:"serializer:json" json:"lockedFields"`
	Raw          map[string]map[string]any `gorm:"serializer:json" json:"raw"`
	CreatedAt    time.Time                 `json:"createdAt"`
	UpdatedAt    time.Time                 `json:"updatedAt"`
}

func (Actor) TableName() string {
	return "actors"
}

// ActorAlias maps alternative names to an Actor ID.
type ActorAlias struct {
	ID      uint   `gorm:"primaryKey" json:"id"`
	ActorID uint   `gorm:"not null;uniqueIndex:idx_actor_alias" json:"actorId"`
	Name    string `gorm:"type:text;not null;uniqueIndex:idx_actor_alias;index" json:"name"`
}

func (ActorAlias) TableName() string {
	return "actor_aliases"
}

// UserTag represents user-owned tags isolated from scraped tags.
type UserTag struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Name      string    `gorm:"type:text;not null;uniqueIndex" json:"name"`
	CreatedAt time.Time `json:"createdAt"`
}

func (UserTag) TableName() string {
	return "user_tags"
}

// MetadataUserTag links Metadata and UserTag (many-to-many).
type MetadataUserTag struct {
	MetadataID uint `gorm:"primaryKey" json:"metadataId"`
	UserTagID  uint `gorm:"primaryKey" json:"userTagId"`
}

func (MetadataUserTag) TableName() string {
	return "metadata_user_tags"
}
