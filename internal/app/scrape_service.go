package app

import (
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"magpie/internal/core/aggregate"
	"magpie/internal/core/config"
	"magpie/internal/core/scraper"
	"magpie/internal/core/task"
	"magpie/internal/model"
)

type SiteInfo struct {
	Name           string `json:"name"`
	DisplayName    string `json:"displayName"`
	DefaultBaseURL string `json:"defaultBaseUrl"`
}

type ScrapeRequest struct {
	Number       string   `json:"number"`
	Sites        []string `json:"sites"`
	ForceRefetch bool     `json:"forceRefetch"`
}

type ScrapeService struct {
	db          *gorm.DB
	registry    *scraper.Registry
	taskMgr     *task.Manager
	metadataSvc *MetadataService
	getConfig   func() config.Config
}

func NewScrapeService(
	db *gorm.DB,
	registry *scraper.Registry,
	taskMgr *task.Manager,
	metadataSvc *MetadataService,
	getConfig func() config.Config,
) *ScrapeService {
	return &ScrapeService{
		db:          db,
		registry:    registry,
		taskMgr:     taskMgr,
		metadataSvc: metadataSvc,
		getConfig:   getConfig,
	}
}

func (s *ScrapeService) ListSites() []SiteInfo {
	sites := s.registry.List()
	out := make([]SiteInfo, 0, len(sites))
	for _, site := range sites {
		out = append(out, SiteInfo{
			Name:           site.Name(),
			DisplayName:    site.DisplayName(),
			DefaultBaseURL: site.DefaultBaseURL(),
		})
	}
	return out
}

func (s *ScrapeService) ScrapeNumber(req ScrapeRequest) (*TaskItem, error) {
	t, err := s.taskMgr.EnqueueScrape(req.Number, req.Sites, req.ForceRefetch)
	if err != nil {
		return nil, err
	}
	item := ToTaskItem(*t)
	return &item, nil
}

func (s *ScrapeService) ScrapeBatch(numbers []string, sites []string, forceRefetch bool) ([]TaskItem, error) {
	var created []TaskItem
	for _, raw := range numbers {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		t, err := s.taskMgr.EnqueueScrape(trimmed, sites, forceRefetch)
		if err != nil {
			return created, err
		}
		created = append(created, ToTaskItem(*t))
	}
	if len(created) == 0 {
		return nil, fmt.Errorf("请至少输入一个有效番号")
	}
	return created, nil
}

// Reaggregate rebuilds unlocked fields offline from cached Raw snapshots using current site/field priority.
func (s *ScrapeService) Reaggregate(metadataID uint) (*MetadataDetail, error) {
	var row model.Metadata
	if err := s.db.First(&row, metadataID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("未找到 ID=%d 的元数据条目", metadataID)
		}
		return nil, err
	}
	if len(row.Raw) == 0 {
		return nil, fmt.Errorf("该条目尚无本地原始站点快照，请先执行刮削")
	}

	cfg := s.getConfig()
	aggregate.ReaggregateFromRaw(&row, cfg.Scraping.SiteOrder, cfg.Scraping.FieldPriority)
	if err := s.db.Save(&row).Error; err != nil {
		return nil, fmt.Errorf("保存重新聚合结果失败: %w", err)
	}
	return s.metadataSvc.GetByID(row.ID)
}
