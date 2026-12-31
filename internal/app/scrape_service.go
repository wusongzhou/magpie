package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"

	"magpie/internal/core/aggregate"
	"magpie/internal/core/applog"
	"magpie/internal/core/browsersync"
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

type SiteCheckResult struct {
	Site        string `json:"site"`
	DisplayName string `json:"displayName"`
	URL         string `json:"url"`
	OK          bool   `json:"ok"`
	StatusCode  int    `json:"statusCode"`
	LatencyMs   int64  `json:"latencyMs"`
	Message     string `json:"message"`
}

type SiteCheckRequest struct {
	Sites        []string          `json:"sites"`
	UseOverrides bool              `json:"useOverrides"`
	ProxyURL     string            `json:"proxyUrl"`
	UserAgent    string            `json:"userAgent"`
	SiteMirrors  map[string]string `json:"siteMirrors"`
	SiteCookies  map[string]string `json:"siteCookies"`
	SiteTokens   map[string]string `json:"siteTokens"`
}

type ScrapeRequest struct {
	MetadataID   uint     `json:"metadataId"`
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
	httpFactory task.HTTPClientFactory
	browserSync *browsersync.Manager
}

// SetScrapeServiceHTTPFactory overrides the HTTP client factory used by ScrapeService (for offline testing).
func SetScrapeServiceHTTPFactory(s *ScrapeService, fn task.HTTPClientFactory) {
	if s != nil {
		s.httpFactory = fn
	}
}

// SetScrapeServiceBrowserSync wires the visible browser session sync manager into ScrapeService.
func SetScrapeServiceBrowserSync(s *ScrapeService, mgr *browsersync.Manager) {
	if s != nil {
		s.browserSync = mgr
	}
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
	t, err := s.taskMgr.EnqueueScrapeForMetadata(req.MetadataID, req.Number, req.Sites, req.ForceRefetch)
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

// TestSite probes a single site using current saved config.
func (s *ScrapeService) TestSite(siteName string) (SiteCheckResult, error) {
	site, ok := s.registry.Get(siteName)
	if !ok {
		return SiteCheckResult{}, fmt.Errorf("未知站点: %s", siteName)
	}
	return s.testSingleSite(site, s.getConfig()), nil
}

// TestSites probes multiple (or all) scraping sites concurrently, optionally using unsaved form overrides.
func (s *ScrapeService) TestSites(req SiteCheckRequest) ([]SiteCheckResult, error) {
	cfg := s.getConfig()
	if req.UseOverrides {
		cfg.Network.ProxyURL = strings.TrimSpace(req.ProxyURL)
		cfg.Network.UserAgent = strings.TrimSpace(req.UserAgent)
		if req.SiteMirrors != nil {
			cfg.Scraping.SiteMirrors = req.SiteMirrors
		}
		if req.SiteCookies != nil {
			cfg.Scraping.SiteCookies = req.SiteCookies
		}
		if req.SiteTokens != nil {
			cfg.Scraping.SiteTokens = req.SiteTokens
		}
	}

	var targetSites []scraper.Site
	if len(req.Sites) > 0 {
		targetSites = s.registry.ResolveOrder(req.Sites)
	} else {
		targetSites = s.registry.List()
	}
	if len(targetSites) == 0 {
		return []SiteCheckResult{}, nil
	}

	timeoutSec := cfg.Network.TimeoutSeconds
	if timeoutSec <= 0 || timeoutSec > 15 {
		timeoutSec = 15
	}
	factory := s.httpFactory
	if factory == nil {
		factory = scraper.NewTLSClient
	}
	sharedClient, clientErr := factory(cfg.Network.ProxyURL, timeoutSec)

	results := make([]SiteCheckResult, len(targetSites))
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for i, site := range targetSites {
		wg.Add(1)
		go func(idx int, st scraper.Site) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[idx] = s.testSingleSiteWithClient(st, cfg, sharedClient, clientErr, timeoutSec)
		}(i, site)
	}
	wg.Wait()
	return results, nil
}

func (s *ScrapeService) testSingleSite(site scraper.Site, cfg config.Config) SiteCheckResult {
	timeoutSec := cfg.Network.TimeoutSeconds
	if timeoutSec <= 0 || timeoutSec > 15 {
		timeoutSec = 15
	}
	factory := s.httpFactory
	if factory == nil {
		factory = scraper.NewTLSClient
	}
	client, err := factory(cfg.Network.ProxyURL, timeoutSec)
	return s.testSingleSiteWithClient(site, cfg, client, err, timeoutSec)
}

func (s *ScrapeService) testSingleSiteWithClient(
	site scraper.Site,
	cfg config.Config,
	client scraper.HTTPClient,
	clientErr error,
	timeoutSec int,
) SiteCheckResult {
	name := site.Name()
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.Scraping.SiteMirrors[name]), "/")
	if baseURL == "" {
		baseURL = strings.TrimRight(site.DefaultBaseURL(), "/")
	}
	cookies := scraper.ParseCookieString(cfg.Scraping.SiteCookies[name])
	token := strings.TrimSpace(cfg.Scraping.SiteTokens[name])

	res := SiteCheckResult{
		Site:        name,
		DisplayName: site.DisplayName(),
		URL:         baseURL + "/",
	}

	headers := map[string]string{}
	if probeable, ok := site.(scraper.ProbeableSite); ok {
		probeURL, probeHeaders, skipReason := probeable.ProbeSpec(baseURL, token)
		if skipReason != "" {
			res.OK = false
			res.Message = skipReason
			return res
		}
		if probeURL != "" {
			res.URL = probeURL
		}
		if probeHeaders != nil {
			headers = probeHeaders
		}
	}

	if clientErr != nil || client == nil {
		res.OK = false
		if clientErr != nil {
			res.Message = clientErr.Error()
		} else {
			res.Message = "HTTP 客户端初始化失败"
		}
		return res
	}
	client = scraper.WrapWithUserAgent(client, cfg.Network.UserAgent)

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutSec)*time.Second)
	defer cancel()

	start := time.Now()
	resp, err := client.Get(ctx, res.URL, headers, cookies)
	res.LatencyMs = time.Since(start).Milliseconds()
	if err != nil {
		res.OK = false
		res.Message = err.Error()
		applog.Warn("site", "[%s] 连通性失败 (%s): %v", name, res.URL, err)
		return res
	}

	res.StatusCode = resp.StatusCode
	if resp.StatusCode >= 200 && resp.StatusCode < 400 {
		res.OK = true
		res.Message = fmt.Sprintf("HTTP %d · %d ms", resp.StatusCode, res.LatencyMs)
		applog.Info("site", "[%s] 连通性正常 (%s) -> %s", name, res.URL, res.Message)
	} else if scraper.IsCloudflareChallenge(resp) {
		res.OK = false
		res.Message = fmt.Sprintf("HTTP %d · 需 Cloudflare 验证", resp.StatusCode)
		applog.Warn("site", "[%s] 连通性被 Cloudflare 验证拦截 (%s) -> HTTP %d (%d ms)", name, res.URL, resp.StatusCode, res.LatencyMs)
	} else {
		res.OK = false
		res.Message = fmt.Sprintf("HTTP %d", resp.StatusCode)
		applog.Warn("site", "[%s] 连通性异常 (%s) -> HTTP %d (%d ms)", name, res.URL, resp.StatusCode, res.LatencyMs)
	}
	return res
}

// OpenSiteBrowser opens a visible Chrome/Edge window pointed at the target site so the user can manually complete login or verification.
func (s *ScrapeService) OpenSiteBrowser(siteName string, proxyURL string, mirrorURL string) (*browsersync.SessionInfo, error) {
	if s.browserSync == nil {
		return nil, fmt.Errorf("浏览器会话同步未初始化")
	}
	site, ok := s.registry.Get(siteName)
	if !ok {
		return nil, fmt.Errorf("未知站点: %s", siteName)
	}
	cfg := s.getConfig()
	baseURL := strings.TrimRight(strings.TrimSpace(mirrorURL), "/")
	if baseURL == "" {
		baseURL = strings.TrimRight(strings.TrimSpace(cfg.Scraping.SiteMirrors[siteName]), "/")
	}
	if baseURL == "" {
		baseURL = strings.TrimRight(site.DefaultBaseURL(), "/")
	}
	effectiveProxy := strings.TrimSpace(proxyURL)
	if effectiveProxy == "" {
		effectiveProxy = strings.TrimSpace(cfg.Network.ProxyURL)
	}
	info, err := s.browserSync.Start(siteName, baseURL+"/", effectiveProxy)
	if err != nil {
		applog.Warn("site", "[%s] 打开会话同步浏览器失败: %v", siteName, err)
		return nil, err
	}
	applog.Info("site", "[%s] 已打开浏览器会话窗口 (%s -> %s)", siteName, info.Browser, info.URL)
	return info, nil
}

// SyncSiteBrowser reads matching cookies (including HttpOnly) and User-Agent from the active browser session and closes it.
func (s *ScrapeService) SyncSiteBrowser() (*browsersync.SessionResult, error) {
	if s.browserSync == nil {
		return nil, fmt.Errorf("浏览器会话同步未初始化")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	res, err := s.browserSync.SyncAndClose(ctx)
	if err != nil {
		applog.Warn("site", "同步浏览器会话失败: %v", err)
		return nil, err
	}
	applog.Info("site", "[%s] 已从浏览器同步 %d 个 Cookie 及 User-Agent", res.Site, res.CookieCount)
	return res, nil
}

// CloseSiteBrowser cancels and closes any open browser session sync window.
func (s *ScrapeService) CloseSiteBrowser() error {
	if s.browserSync == nil {
		return nil
	}
	return s.browserSync.Cancel()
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
	order := cfg.Scraping.SiteOrder
	if route, ok := cfg.Scraping.ContentRoutes[row.ContentType]; ok && len(route) > 0 {
		order = route
	}
	aggregate.ReaggregateFromRaw(&row, order, cfg.Scraping.FieldPriority)
	if err := s.db.Save(&row).Error; err != nil {
		return nil, fmt.Errorf("保存重新聚合结果失败: %w", err)
	}
	return s.metadataSvc.GetByID(row.ID)
}
