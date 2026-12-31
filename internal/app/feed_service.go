package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"magpie/internal/core/config"
	"magpie/internal/core/feed"
	"magpie/internal/core/scraper"
	"magpie/internal/model"
)

type FeedDTO struct {
	ID          uint   `json:"id"`
	Name        string `json:"name"`
	URL         string `json:"url"`
	Enabled     bool   `json:"enabled"`
	AutoScrape  bool   `json:"autoScrape"`
	ItemCount   int64  `json:"itemCount"`
	LastFetchAt string `json:"lastFetchAt"`
	LastError   string `json:"lastError"`
}

type FeedItemDTO struct {
	ID        uint   `json:"id"`
	FeedID    uint   `json:"feedId"`
	Title     string `json:"title"`
	Link      string `json:"link"`
	Number    string `json:"number"`
	CreatedAt string `json:"createdAt"`
}

type CreateFeedRequest struct {
	Name       string `json:"name"`
	URL        string `json:"url"`
	AutoScrape bool   `json:"autoScrape"`
}

type FeedService struct {
	db            *gorm.DB
	poller        *feed.Poller
	getConfig     func() config.Config
	newHTTPClient func(proxyURL string, timeoutSeconds int) (scraper.HTTPClient, error)
}

func NewFeedService(
	db *gorm.DB,
	poller *feed.Poller,
	getConfig func() config.Config,
	newHTTPClient func(proxyURL string, timeoutSeconds int) (scraper.HTTPClient, error),
) *FeedService {
	if newHTTPClient == nil {
		newHTTPClient = scraper.NewTLSClient
	}
	return &FeedService{
		db:            db,
		poller:        poller,
		getConfig:     getConfig,
		newHTTPClient: newHTTPClient,
	}
}

func (s *FeedService) List() ([]FeedDTO, error) {
	var rows []model.Feed
	if err := s.db.Order("id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}

	counts := make(map[uint]int64, len(rows))
	type cntRow struct {
		FeedID uint
		Cnt    int64
	}
	var cnts []cntRow
	_ = s.db.Model(&model.FeedItem{}).Select("feed_id, COUNT(*) AS cnt").Group("feed_id").Scan(&cnts).Error
	for _, c := range cnts {
		counts[c.FeedID] = c.Cnt
	}

	out := make([]FeedDTO, 0, len(rows))
	for _, r := range rows {
		lastFetch := ""
		if r.LastFetchAt != nil {
			lastFetch = r.LastFetchAt.Format(time.RFC3339)
		}
		out = append(out, FeedDTO{
			ID:          r.ID,
			Name:        r.Name,
			URL:         r.URL,
			Enabled:     r.Enabled,
			AutoScrape:  r.AutoScrape,
			ItemCount:   counts[r.ID],
			LastFetchAt: lastFetch,
			LastError:   r.LastError,
		})
	}
	return out, nil
}

func (s *FeedService) Create(req CreateFeedRequest) (*FeedDTO, error) {
	rawURL := strings.TrimSpace(req.URL)
	if rawURL == "" {
		return nil, fmt.Errorf("订阅地址不能为空")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = rawURL
	}
	row := model.Feed{
		Name:       name,
		URL:        rawURL,
		Enabled:    true,
		AutoScrape: req.AutoScrape,
	}
	if err := s.db.Create(&row).Error; err != nil {
		return nil, fmt.Errorf("添加订阅失败: %w", err)
	}
	return &FeedDTO{
		ID:         row.ID,
		Name:       row.Name,
		URL:        row.URL,
		Enabled:    row.Enabled,
		AutoScrape: row.AutoScrape,
	}, nil
}

func (s *FeedService) Delete(id uint) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("feed_id = ?", id).Delete(&model.FeedItem{}).Error; err != nil {
			return err
		}
		res := tx.Delete(&model.Feed{}, id)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return fmt.Errorf("未找到 ID=%d 的订阅源", id)
		}
		return nil
	})
}

func (s *FeedService) FetchNow(id uint) (*feed.FetchResult, error) {
	var f model.Feed
	if err := s.db.First(&f, id).Error; err != nil {
		return nil, fmt.Errorf("未找到 ID=%d 的订阅源", id)
	}
	cfg := s.getConfig()
	client, err := s.newHTTPClient(cfg.Network.ProxyURL, cfg.Network.TimeoutSeconds)
	if err != nil {
		return nil, err
	}
	client = scraper.WrapWithUserAgent(client, cfg.Network.UserAgent)
	cookies := feed.MatchSiteCookies(f.URL, cfg.Scraping.SiteCookies, cfg.Scraping.SiteMirrors)
	return s.poller.FetchFeedWithCookies(context.Background(), &f, client, cookies)
}

func (s *FeedService) ListItems(feedID uint, limit int) ([]FeedItemDTO, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	q := s.db.Model(&model.FeedItem{})
	if feedID > 0 {
		q = q.Where("feed_id = ?", feedID)
	}
	var rows []model.FeedItem
	if err := q.Order("id DESC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]FeedItemDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, FeedItemDTO{
			ID:        r.ID,
			FeedID:    r.FeedID,
			Title:     r.Title,
			Link:      r.Link,
			Number:    r.Number,
			CreatedAt: r.CreatedAt.Format(time.RFC3339),
		})
	}
	return out, nil
}
