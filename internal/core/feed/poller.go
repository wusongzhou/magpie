package feed

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mmcdole/gofeed"
	"gorm.io/gorm"

	"magpie/internal/core/parsing"
	"magpie/internal/core/scraper"
	"magpie/internal/model"
)

type FetchResult struct {
	TotalItems   int `json:"totalItems"`
	NewItems     int `json:"newItems"`
	QueuedScrape int `json:"queuedScrape"`
}

type ScrapeEnqueuer func(number string, sites []string, forceRefetch bool) (*model.Task, error)

type Poller struct {
	db            *gorm.DB
	enqueueScrape ScrapeEnqueuer
}

func NewPoller(db *gorm.DB, enqueueScrape ScrapeEnqueuer) *Poller {
	return &Poller{
		db:            db,
		enqueueScrape: enqueueScrape,
	}
}

func (p *Poller) FetchFeed(ctx context.Context, f *model.Feed, client scraper.HTTPClient) (*FetchResult, error) {
	if f == nil || strings.TrimSpace(f.URL) == "" {
		return nil, fmt.Errorf("订阅地址不能为空")
	}

	resp, err := client.Get(ctx, f.URL, map[string]string{
		"Accept": "application/rss+xml, application/atom+xml, application/xml, text/xml, */*",
	}, nil)
	if err != nil {
		p.recordError(f.ID, err.Error())
		return nil, err
	}
	if resp.StatusCode >= 400 {
		errMsg := fmt.Sprintf("HTTP %d", resp.StatusCode)
		p.recordError(f.ID, errMsg)
		return nil, fmt.Errorf("获取订阅失败: %s", errMsg)
	}

	parsed, err := gofeed.NewParser().Parse(bytes.NewReader(resp.Body))
	if err != nil {
		p.recordError(f.ID, err.Error())
		return nil, fmt.Errorf("解析 RSS/Atom 失败: %w", err)
	}

	res := &FetchResult{TotalItems: len(parsed.Items)}
	queuedNumbers := make(map[string]struct{})

	for _, item := range parsed.Items {
		itemKey := strings.TrimSpace(item.GUID)
		if itemKey == "" {
			itemKey = strings.TrimSpace(item.Link)
		}
		if itemKey == "" {
			itemKey = strings.TrimSpace(item.Title)
		}
		if itemKey == "" {
			continue
		}

		var existing model.FeedItem
		findErr := p.db.Where("feed_id = ? AND item_key = ?", f.ID, itemKey).First(&existing).Error
		if findErr == nil {
			continue
		}
		if !errors.Is(findErr, gorm.ErrRecordNotFound) {
			continue
		}

		num := parsing.ExtractNumberFromText(item.Title)
		if num == "" && item.Link != "" {
			num = parsing.ExtractNumberFromText(item.Link)
		}
		// Only treat extracted value as a valid number if it contains digits and a separator or FC2/date pattern.
		if num != "" && !looksLikeCode(num) {
			num = ""
		}

		fi := model.FeedItem{
			FeedID:  f.ID,
			ItemKey: itemKey,
			Title:   strings.TrimSpace(item.Title),
			Link:    strings.TrimSpace(item.Link),
			Number:  num,
		}
		if err := p.db.Create(&fi).Error; err != nil {
			continue
		}
		res.NewItems++

		if f.AutoScrape && num != "" && p.enqueueScrape != nil {
			fold := parsing.FoldNumber(num)
			if _, dup := queuedNumbers[fold]; dup {
				continue
			}
			// Skip scraping if metadata already exists.
			var existingMeta model.Metadata
			if err := p.db.Where("number = ? COLLATE NOCASE", num).First(&existingMeta).Error; errors.Is(err, gorm.ErrRecordNotFound) {
				if _, qErr := p.enqueueScrape(num, nil, false); qErr == nil {
					queuedNumbers[fold] = struct{}{}
					res.QueuedScrape++
				}
			}
		}
	}

	now := time.Now()
	_ = p.db.Model(&model.Feed{}).Where("id = ?", f.ID).Updates(map[string]any{
		"last_fetch_at": &now,
		"last_error":    "",
	}).Error

	return res, nil
}

func (p *Poller) recordError(feedID uint, errMsg string) {
	now := time.Now()
	_ = p.db.Model(&model.Feed{}).Where("id = ?", feedID).Updates(map[string]any{
		"last_fetch_at": &now,
		"last_error":    errMsg,
	}).Error
}

func looksLikeCode(s string) bool {
	hasDigit := false
	hasSep := false
	for _, r := range s {
		if r >= '0' && r <= '9' {
			hasDigit = true
		}
		if r == '-' || r == '_' {
			hasSep = true
		}
	}
	return hasDigit && hasSep && len(s) <= 24
}
