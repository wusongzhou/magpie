package model

import "time"

// Feed represents an RSS/Atom subscription source for discovering new numbers.
type Feed struct {
	ID          uint       `gorm:"primaryKey" json:"id"`
	Name        string     `gorm:"type:text;not null" json:"name"`
	URL         string     `gorm:"type:text;not null;uniqueIndex" json:"url"`
	Enabled     bool       `gorm:"not null;default:true" json:"enabled"`
	AutoScrape  bool       `gorm:"not null;default:true" json:"autoScrape"`
	LastFetchAt *time.Time `json:"lastFetchAt"`
	LastError   string     `gorm:"type:text;not null;default:''" json:"lastError"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

func (Feed) TableName() string {
	return "feeds"
}

// FeedItem tracks seen entries per Feed for deduplication.
type FeedItem struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	FeedID    uint      `gorm:"not null;uniqueIndex:idx_feed_item_key" json:"feedId"`
	ItemKey   string    `gorm:"type:text;not null;uniqueIndex:idx_feed_item_key" json:"itemKey"`
	Title     string    `gorm:"type:text;not null;default:''" json:"title"`
	Link      string    `gorm:"type:text;not null;default:''" json:"link"`
	Number    string    `gorm:"type:text;not null;default:'';index" json:"number"`
	CreatedAt time.Time `json:"createdAt"`
}

func (FeedItem) TableName() string {
	return "feed_items"
}
