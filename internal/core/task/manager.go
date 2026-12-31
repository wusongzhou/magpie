package task

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"

	"magpie/internal/core/actor"
	"magpie/internal/core/aggregate"
	"magpie/internal/core/applog"
	"magpie/internal/core/config"
	"magpie/internal/core/library"
	"magpie/internal/core/mediaserver"
	"magpie/internal/core/organize"
	"magpie/internal/core/parsing"
	"magpie/internal/core/resource"
	"magpie/internal/core/scraper"
	"magpie/internal/model"
)

const (
	KindScrape   = "scrape"
	KindScan     = "scan"
	KindOrganize = "organize"

	StatusPending   = "pending"
	StatusRunning   = "running"
	StatusSucceeded = "succeeded"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
)

type EventEmitter func(eventName string, payload any)
type HTTPClientFactory func(proxyURL string, timeoutSeconds int) (scraper.HTTPClient, error)

type Manager struct {
	db         *gorm.DB
	registry   *scraper.Registry
	resStore   *resource.Store
	scanner    *library.Scanner
	organizer  *organize.Organizer
	getConfig  func() config.Config
	clientPool *scraper.ClientPool
	breaker    *scraper.SiteBreaker
	emit       EventEmitter

	taskMu sync.Mutex
	queue  chan uint
	stopCh chan struct{}
	wg     sync.WaitGroup
}

func NewManager(
	db *gorm.DB,
	registry *scraper.Registry,
	resStore *resource.Store,
	getConfig func() config.Config,
	newHTTPClient HTTPClientFactory,
	emit EventEmitter,
) *Manager {
	var limiter *scraper.HostLimiter
	if newHTTPClient == nil {
		newHTTPClient = scraper.NewTLSClient
		limiter = scraper.NewHostLimiter(scraper.DefaultHostInterval)
	}
	return &Manager{
		db:         db,
		registry:   registry,
		resStore:   resStore,
		getConfig:  getConfig,
		clientPool: scraper.NewClientPool(newHTTPClient, limiter),
		breaker:    scraper.NewSiteBreaker(scraper.DefaultBreakerFailures, scraper.DefaultBreakerCooldown),
		emit:       emit,
		queue:      make(chan uint, 256),
		stopCh:     make(chan struct{}),
	}
}

func (m *Manager) SetEmitter(emit EventEmitter) {
	m.emit = emit
}

func (m *Manager) SetScanner(scanner *library.Scanner) {
	m.scanner = scanner
}

func (m *Manager) SetOrganizer(organizer *organize.Organizer) {
	m.organizer = organizer
}

func (m *Manager) emitEvent(name string, payload any) {
	if m.emit != nil {
		m.emit(name, payload)
	}
}

// Start recovers interrupted tasks, launches background workers, and resumes pending tasks.
func (m *Manager) Start(ctx context.Context) {
	_ = m.db.Model(&model.Task{}).
		Where("status = ?", StatusRunning).
		Updates(map[string]any{
			"status": StatusFailed,
			"error":  "应用重启中断",
		}).Error

	const workerCount = 2
	for i := 0; i < workerCount; i++ {
		m.wg.Add(1)
		go func() {
			defer m.wg.Done()
			m.workerLoop(ctx)
		}()
	}
	go func() {
		<-ctx.Done()
		close(m.stopCh)
	}()

	var pending []model.Task
	if err := m.db.Where("status = ?", StatusPending).Order("id ASC").Find(&pending).Error; err == nil {
		for _, t := range pending {
			m.push(t.ID)
		}
	}
}

func (m *Manager) Wait() {
	m.wg.Wait()
}

func (m *Manager) push(taskID uint) {
	select {
	case m.queue <- taskID:
	case <-m.stopCh:
	default:
		go func() {
			select {
			case m.queue <- taskID:
			case <-m.stopCh:
			}
		}()
	}
}

func (m *Manager) EnqueueScrape(number string, sites []string, forceRefetch bool) (*model.Task, error) {
	return m.EnqueueScrapeForMetadata(0, number, sites, forceRefetch)
}

func (m *Manager) EnqueueScrapeForMetadata(metadataID uint, number string, sites []string, forceRefetch bool) (*model.Task, error) {
	normalized := parsing.ExtractNumberFromText(number)
	if normalized == "" {
		return nil, fmt.Errorf("番号不能为空")
	}

	// Coalesce duplicate in-flight scrape tasks for the same number / metadataId.
	var activeTasks []model.Task
	if err := m.db.Where("kind = ? AND status IN ?", KindScrape, []string{StatusPending, StatusRunning}).Find(&activeTasks).Error; err == nil {
		targetFold := parsing.FoldNumber(normalized)
		for i := range activeTasks {
			at := activeTasks[i]
			atMetaID := payloadUint(at.Payload, "metadataId")
			atNum, _ := at.Payload["number"].(string)
			if metadataID > 0 && atMetaID == metadataID {
				return &at, nil
			}
			if metadataID == 0 && atMetaID == 0 && parsing.FoldNumber(atNum) == targetFold {
				return &at, nil
			}
		}
	}

	payload := map[string]any{
		"number":       normalized,
		"sites":        sites,
		"forceRefetch": forceRefetch,
	}
	if metadataID > 0 {
		payload["metadataId"] = metadataID
	}
	t := model.Task{
		Kind:     KindScrape,
		Status:   StatusPending,
		Payload:  payload,
		Progress: 0,
		Message:  fmt.Sprintf("等待刮削 %s", normalized),
	}
	if err := m.db.Create(&t).Error; err != nil {
		return nil, fmt.Errorf("create scrape task: %w", err)
	}

	m.emitEvent("task:updated", t)
	m.push(t.ID)
	return &t, nil
}

func (m *Manager) EnqueueScan(libraryID uint) (*model.Task, error) {
	var lib model.Library
	if err := m.db.First(&lib, libraryID).Error; err != nil {
		return nil, fmt.Errorf("未找到 ID=%d 的媒体库", libraryID)
	}
	t := model.Task{
		Kind:   KindScan,
		Status: StatusPending,
		Payload: map[string]any{
			"libraryId": libraryID,
		},
		Progress: 0,
		Message:  fmt.Sprintf("等待扫描媒体库「%s」", lib.Name),
	}
	if err := m.db.Create(&t).Error; err != nil {
		return nil, fmt.Errorf("create scan task: %w", err)
	}
	m.emitEvent("task:updated", t)
	m.push(t.ID)
	return &t, nil
}

func (m *Manager) EnqueueOrganize(fileIDs []uint) (*model.Task, error) {
	if len(fileIDs) == 0 {
		return nil, fmt.Errorf("请选择至少一个待整理的本地文件")
	}
	t := model.Task{
		Kind:   KindOrganize,
		Status: StatusPending,
		Payload: map[string]any{
			"fileIds": fileIDs,
		},
		Progress: 0,
		Message:  fmt.Sprintf("等待整理 %d 个本地文件", len(fileIDs)),
	}
	if err := m.db.Create(&t).Error; err != nil {
		return nil, fmt.Errorf("create organize task: %w", err)
	}
	m.emitEvent("task:updated", t)
	m.push(t.ID)
	return &t, nil
}

func (m *Manager) workerLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case taskID := <-m.queue:
			m.executeTask(ctx, taskID)
		}
	}
}

func (m *Manager) updateTask(t *model.Task, status string, progress int, msg string, errMsg string) {
	m.taskMu.Lock()
	t.Status = status
	t.Progress = progress
	t.Message = msg
	t.Error = errMsg
	snapshot := *t
	m.taskMu.Unlock()

	_ = m.db.Model(&model.Task{}).Where("id = ?", snapshot.ID).Updates(map[string]any{
		"status":   status,
		"progress": progress,
		"message":  msg,
		"error":    errMsg,
	}).Error
	m.emitEvent("task:updated", snapshot)
}

func (m *Manager) executeTask(ctx context.Context, taskID uint) {
	var t model.Task
	if err := m.db.First(&t, taskID).Error; err != nil {
		return
	}
	if t.Status != StatusPending {
		return
	}

	switch t.Kind {
	case KindScrape:
		m.runScrape(ctx, &t)
	case KindScan:
		m.runScan(ctx, &t)
	case KindOrganize:
		m.runOrganize(ctx, &t)
	default:
		m.updateTask(&t, StatusFailed, 100, "未知任务类型", fmt.Sprintf("unsupported task kind: %s", t.Kind))
	}
}

func payloadStringSlice(payload map[string]any, key string) []string {
	raw, ok := payload[key]
	if !ok || raw == nil {
		return nil
	}
	switch v := raw.(type) {
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return out
	}
	return nil
}

func payloadUint(payload map[string]any, key string) uint {
	raw, ok := payload[key]
	if !ok || raw == nil {
		return 0
	}
	switch v := raw.(type) {
	case uint:
		return v
	case int:
		if v > 0 {
			return uint(v)
		}
	case float64:
		if v > 0 {
			return uint(v)
		}
	}
	return 0
}

func payloadUintSlice(payload map[string]any, key string) []uint {
	raw, ok := payload[key]
	if !ok || raw == nil {
		return nil
	}
	switch v := raw.(type) {
	case []uint:
		return v
	case []any:
		out := make([]uint, 0, len(v))
		for _, item := range v {
			switch n := item.(type) {
			case float64:
				if n > 0 {
					out = append(out, uint(n))
				}
			case int:
				if n > 0 {
					out = append(out, uint(n))
				}
			case uint:
				if n > 0 {
					out = append(out, n)
				}
			}
		}
		return out
	}
	return nil
}

func (m *Manager) runScan(ctx context.Context, t *model.Task) {
	if m.scanner == nil {
		m.updateTask(t, StatusFailed, 100, "扫描器未初始化", "scanner is nil")
		return
	}
	libID := payloadUint(t.Payload, "libraryId")
	var lib model.Library
	if err := m.db.First(&lib, libID).Error; err != nil {
		m.updateTask(t, StatusFailed, 100, "媒体库不存在", err.Error())
		return
	}

	m.updateTask(t, StatusRunning, 10, fmt.Sprintf("正在扫描媒体库「%s」...", lib.Name), "")
	res, err := m.scanner.ScanLibrary(ctx, lib)
	if err != nil {
		m.updateTask(t, StatusFailed, 100, fmt.Sprintf("扫描「%s」失败", lib.Name), err.Error())
		return
	}

	msg := fmt.Sprintf("扫描「%s」完成：新增 %d，更新 %d，关联 %d，入队刮削 %d，清理失效 %d",
		lib.Name, res.Added, res.Updated, res.Linked, res.QueuedScrape, res.Removed)
	m.updateTask(t, StatusSucceeded, 100, msg, "")
	m.emitEvent("library:updated", lib.Name)
}

func (m *Manager) runOrganize(ctx context.Context, t *model.Task) {
	if m.organizer == nil {
		m.updateTask(t, StatusFailed, 100, "整理器未初始化", "organizer is nil")
		return
	}
	fileIDs := payloadUintSlice(t.Payload, "fileIds")
	if len(fileIDs) == 0 {
		m.updateTask(t, StatusFailed, 100, "缺少待整理文件", "empty fileIds")
		return
	}

	cfg := m.getConfig()
	m.updateTask(t, StatusRunning, 5, fmt.Sprintf("开始整理 %d 个本地文件...", len(fileIDs)), "")

	succeeded := 0
	var errs []string
	for i, fid := range fileIDs {
		if ctx.Err() != nil {
			m.updateTask(t, StatusCancelled, 100, "整理任务已取消", ctx.Err().Error())
			return
		}
		var mf model.MediaFile
		if err := m.db.First(&mf, fid).Error; err != nil {
			errs = append(errs, fmt.Sprintf("file#%d: %v", fid, err))
			continue
		}
		if mf.MetadataID == nil {
			errs = append(errs, fmt.Sprintf("file#%d: 尚未关联元数据", fid))
			continue
		}
		var meta model.Metadata
		if err := m.db.First(&meta, *mf.MetadataID).Error; err != nil {
			errs = append(errs, fmt.Sprintf("file#%d: 元数据不存在", fid))
			continue
		}
		var lib model.Library
		if err := m.db.First(&lib, mf.LibraryID).Error; err != nil {
			errs = append(errs, fmt.Sprintf("file#%d: 媒体库不存在", fid))
			continue
		}

		progress := 10 + ((i + 1) * 85 / len(fileIDs))
		m.updateTask(t, StatusRunning, progress, fmt.Sprintf("正在整理 %s (%d/%d)...", meta.Number, i+1, len(fileIDs)), "")

		if _, err := m.organizer.OrganizeFile(ctx, &mf, &meta, &lib, cfg); err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", meta.Number, err))
			continue
		}
		succeeded++
	}

	if succeeded == 0 {
		m.updateTask(t, StatusFailed, 100, "整理失败", strings.Join(errs, "; "))
		return
	}
	msg := fmt.Sprintf("整理完成：成功 %d / %d", succeeded, len(fileIDs))
	errStr := strings.Join(errs, "; ")
	m.updateTask(t, StatusSucceeded, 100, msg, errStr)
	m.emitEvent("library:updated", "organize")

	if cfg.MediaServer.NotifyOnOrganize {
		msClient := mediaserver.NewClient(cfg.MediaServer)
		if msClient.Enabled() {
			go func() {
				refreshCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				_ = msClient.RefreshLibrary(refreshCtx)
			}()
		}
	}
}

func (m *Manager) runScrape(ctx context.Context, t *model.Task) {
	number, _ := t.Payload["number"].(string)
	number = strings.TrimSpace(number)
	if number == "" {
		m.updateTask(t, StatusFailed, 100, "任务参数缺少番号", "missing number")
		return
	}
	requestedSites := payloadStringSlice(t.Payload, "sites")
	forceRefetch, _ := t.Payload["forceRefetch"].(bool)

	cfg := m.getConfig()
	contentType := parsing.GuessContentType(number)
	targetMetaID := payloadUint(t.Payload, "metadataId")

	var existing model.Metadata
	hasExisting := false
	if targetMetaID > 0 {
		if err := m.db.First(&existing, targetMetaID).Error; err == nil {
			hasExisting = true
			if strings.TrimSpace(existing.ContentType) != "" {
				contentType = existing.ContentType
			}
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			m.updateTask(t, StatusFailed, 100, "查询目标元数据失败", err.Error())
			return
		}
	} else {
		var matches []model.Metadata
		if err := m.db.Where("number = ? COLLATE NOCASE", number).Order("updated_at DESC").Find(&matches).Error; err != nil {
			m.updateTask(t, StatusFailed, 100, "查询现有元数据失败", err.Error())
			return
		}
		if len(matches) == 1 {
			existing = matches[0]
			hasExisting = true
			if strings.TrimSpace(existing.ContentType) != "" {
				contentType = existing.ContentType
			}
		} else if len(matches) > 1 {
			picked := matches[0]
			for _, cand := range matches {
				if strings.EqualFold(cand.ContentType, contentType) {
					picked = cand
					break
				}
			}
			existing = picked
			hasExisting = true
			if strings.TrimSpace(existing.ContentType) != "" {
				contentType = existing.ContentType
			}
		}
	}

	order := requestedSites
	if len(order) == 0 {
		if route, ok := cfg.Scraping.ContentRoutes[contentType]; ok && len(route) > 0 {
			order = route
		} else {
			order = cfg.Scraping.SiteOrder
		}
	}
	targetSites := m.registry.ResolveOrder(order)
	if len(targetSites) == 0 {
		m.updateTask(t, StatusFailed, 100, "没有可用的刮削站点", "no scraping sites configured")
		return
	}

	m.updateTask(t, StatusRunning, 5, fmt.Sprintf("开始刮削 %s (%s · %d 个站点)", number, contentType, len(targetSites)), "")
	applog.Info("scrape", "开始刮削 %s (类型=%s, 站点=%d)", number, contentType, len(targetSites))

	client, err := m.clientPool.Get(cfg.Network.ProxyURL, cfg.Network.TimeoutSeconds)
	if err != nil {
		m.updateTask(t, StatusFailed, 100, "初始化网络客户端失败", err.Error())
		return
	}
	client = scraper.WrapWithUserAgent(client, cfg.Network.UserAgent)

	rawBySite := make(map[string]*scraper.RawMetadata)
	newFetched := make(map[string]*scraper.RawMetadata)
	urlReferer := make(map[string]string)

	if hasExisting && len(existing.Raw) > 0 {
		for siteName, rawMap := range existing.Raw {
			if rm, rErr := scraper.RawMetadataFromMap(siteName, rawMap); rErr == nil && rm != nil {
				rawBySite[siteName] = rm
			}
		}
	}

	type siteResult struct {
		site    scraper.Site
		rm      *scraper.RawMetadata
		cached  bool
		errText string
	}

	const waveSize = 4
	siteTimeoutSec := cfg.Network.TimeoutSeconds * 2
	if siteTimeoutSec < 20 {
		siteTimeoutSec = 20
	}
	if siteTimeoutSec > 45 {
		siteTimeoutSec = 45
	}
	siteTimeout := time.Duration(siteTimeoutSec) * time.Second

	var siteErrors []string
	hitCount := 0
	completed := 0
	var progressMu sync.Mutex

	for waveStart := 0; waveStart < len(targetSites); waveStart += waveSize {
		if ctx.Err() != nil {
			m.updateTask(t, StatusCancelled, 100, "任务已取消", ctx.Err().Error())
			return
		}
		waveEnd := waveStart + waveSize
		if waveEnd > len(targetSites) {
			waveEnd = len(targetSites)
		}
		wave := targetSites[waveStart:waveEnd]
		results := make([]siteResult, len(wave))
		var waveWG sync.WaitGroup

		for i, site := range wave {
			siteName := site.Name()
			if !forceRefetch {
				if cached, ok := rawBySite[siteName]; ok && cached != nil {
					results[i] = siteResult{site: site, rm: cached, cached: true}
					progressMu.Lock()
					completed++
					progressMu.Unlock()
					continue
				}
			}
			if ok, rem := m.breaker.Allow(siteName); !ok {
				msg := fmt.Sprintf("熔断冷却中 (%ds)", int(rem.Seconds())+1)
				results[i] = siteResult{site: site, errText: fmt.Sprintf("%s: %s", siteName, msg)}
				applog.Warn("scrape", "[%s] %s 跳过: %s", siteName, number, msg)
				progressMu.Lock()
				completed++
				progressMu.Unlock()
				continue
			}

			waveWG.Add(1)
			go func(idx int, st scraper.Site) {
				defer waveWG.Done()
				if ctx.Err() != nil {
					return
				}

				stName := st.Name()
				opts := scraper.FetchOptions{
					ProxyURL:       cfg.Network.ProxyURL,
					TimeoutSeconds: cfg.Network.TimeoutSeconds,
					BaseURL:        cfg.Scraping.SiteMirrors[stName],
					Cookie:         cfg.Scraping.SiteCookies[stName],
					APIToken:       cfg.Scraping.SiteTokens[stName],
					ContentType:    contentType,
				}

				siteCtx, cancelSite := context.WithTimeout(ctx, siteTimeout)
				defer cancelSite()

				rm, fetchErr := st.Fetch(siteCtx, client, number, opts)
				if fetchErr != nil {
					results[idx] = siteResult{site: st, errText: fmt.Sprintf("%s: %v", stName, fetchErr)}
					if m.breaker.RecordFailure(stName, fetchErr) {
						applog.Warn("scrape", "[%s] 连续异常，已触发短暂熔断冷却", stName)
					}
					applog.Warn("scrape", "[%s] %s 跳过: %v", stName, number, fetchErr)
				} else if rm != nil {
					m.breaker.RecordSuccess(stName)
					results[idx] = siteResult{site: st, rm: rm}
					applog.Info("scrape", "[%s] %s 命中: %s", stName, number, rm.Title)
				}

				progressMu.Lock()
				completed++
				done := completed
				progressMu.Unlock()
				progress := 10 + (done * 60 / len(targetSites))
				m.updateTask(t, StatusRunning, progress, fmt.Sprintf("刮削 %s (%d/%d 个站点完成)...", number, done, len(targetSites)), "")
			}(i, site)
		}
		waveWG.Wait()

		if ctx.Err() != nil {
			m.updateTask(t, StatusCancelled, 100, "任务已取消", ctx.Err().Error())
			return
		}

		for _, r := range results {
			if r.site == nil {
				continue
			}
			if r.errText != "" {
				siteErrors = append(siteErrors, r.errText)
				continue
			}
			if r.rm != nil {
				hitCount++
				rawBySite[r.site.Name()] = r.rm
				if !r.cached {
					newFetched[r.site.Name()] = r.rm
				}
				m.recordSiteReferers(r.site, r.rm, cfg, urlReferer)
			}
		}

		// Short-circuit remaining lower-priority fallback waves once core fields are satisfied.
		if len(requestedSites) == 0 && !forceRefetch && waveEnd < len(targetSites) && hasCoreFieldsSatisfied(rawBySite) {
			skipped := len(targetSites) - waveEnd
			applog.Info("scrape", "%s 核心字段已齐备，跳过剩余 %d 个低优兜底站点", number, skipped)
			break
		}
	}

	if len(rawBySite) == 0 {
		errSummary := strings.Join(siteErrors, "; ")
		if errSummary == "" {
			errSummary = "所有站点均未找到该番号"
		}
		m.updateTask(t, StatusFailed, 100, fmt.Sprintf("刮削 %s 失败", number), errSummary)
		applog.Error("scrape", "刮削 %s 失败: %s", number, errSummary)
		return
	}

	m.updateTask(t, StatusRunning, 75, fmt.Sprintf("正在聚合 %s 多源元数据...", number), "")

	aggOrder := order
	if len(aggOrder) == 0 {
		aggOrder = cfg.Scraping.SiteOrder
	}
	agg := aggregate.Aggregate(number, rawBySite, aggOrder, cfg.Scraping.FieldPriority)

	var meta model.Metadata
	if hasExisting {
		meta = existing
	} else {
		meta = model.Metadata{
			Number:      number,
			ContentType: parsing.GuessContentType(number),
			Title:       number,
		}
	}
	aggregate.ApplyAuto(&meta, agg, newFetched)
	if len(meta.Actors) > 0 {
		if synced, syncErr := actor.SyncFromNames(m.db, meta.Actors, meta.ActorGenders); syncErr == nil {
			meta.Actors = synced
		}
		actorImages := make(map[string]string)
		for siteName, rm := range rawBySite {
			if rm == nil {
				continue
			}
			referer := ""
			if st, ok := m.registry.Get(siteName); ok && st.SameOriginReferer() {
				referer = rm.SourceURL
			}
			for _, ra := range rm.Actors {
				imgURL := strings.TrimSpace(ra.ImageURL)
				name := strings.TrimSpace(ra.Name)
				if name == "" || imgURL == "" {
					continue
				}
				if _, exists := actorImages[name]; exists {
					continue
				}
				actorImages[name] = imgURL
				if m.resStore != nil {
					_, _ = m.resStore.Download(ctx, client, imgURL, referer)
				}
			}
		}
		actor.BackfillImages(m.db, actorImages)
	}

	m.updateTask(t, StatusRunning, 85, fmt.Sprintf("正在下载 %s 封面与资源...", number), "")
	m.downloadConfiguredResources(ctx, client, &meta, cfg.Scraping.DownloadResources, urlReferer)

	if hasExisting {
		if err := m.db.Save(&meta).Error; err != nil {
			m.updateTask(t, StatusFailed, 100, "保存元数据失败", err.Error())
			return
		}
	} else {
		if err := m.db.Create(&meta).Error; err != nil {
			m.updateTask(t, StatusFailed, 100, "写入元数据失败", err.Error())
			return
		}
	}

	// Automatically link any unlinked local video files matching this number!
	if m.scanner != nil {
		if linkedCnt, autoOrgIDs, linkErr := m.scanner.AutoLinkByMetadata(&meta); linkErr == nil && linkedCnt > 0 {
			if len(autoOrgIDs) > 0 {
				_, _ = m.EnqueueOrganize(autoOrgIDs)
			}
		}
	}

	msg := fmt.Sprintf("完成 %s（命中 %d 个站点）", meta.Number, hitCount)
	if len(siteErrors) > 0 {
		msg += fmt.Sprintf("，部分站点跳过: %s", strings.Join(siteErrors, "; "))
	}
	m.updateTask(t, StatusSucceeded, 100, msg, "")
	applog.Info("scrape", "%s", msg)
	m.emitEvent("metadata:updated", meta.ID)
}

func hasCoreFieldsSatisfied(rawBySite map[string]*scraper.RawMetadata) bool {
	var hasTitle, hasImage, hasActors, hasDate, hasStudio bool
	for _, rm := range rawBySite {
		if rm == nil {
			continue
		}
		if strings.TrimSpace(rm.Title) != "" {
			hasTitle = true
		}
		if len(rm.ThumbURLs) > 0 || len(rm.PosterURLs) > 0 {
			hasImage = true
		}
		if len(rm.Actors) > 0 {
			hasActors = true
		}
		if strings.TrimSpace(rm.ReleaseDate) != "" {
			hasDate = true
		}
		if strings.TrimSpace(rm.Studio) != "" {
			hasStudio = true
		}
	}
	return hasTitle && hasImage && hasActors && hasDate && hasStudio
}

func (m *Manager) recordSiteReferers(site scraper.Site, rm *scraper.RawMetadata, cfg config.Config, out map[string]string) {
	if !site.SameOriginReferer() {
		return
	}
	ref := strings.TrimSpace(cfg.Scraping.SiteMirrors[site.Name()])
	if ref == "" {
		ref = site.DefaultBaseURL()
	}
	if u, err := url.Parse(ref); err == nil && u.Scheme != "" && u.Host != "" {
		ref = u.Scheme + "://" + u.Host + "/"
	}
	for _, u := range rm.PosterURLs {
		out[u] = ref
	}
	for _, u := range rm.ThumbURLs {
		out[u] = ref
	}
	for _, u := range rm.Extrafanart {
		out[u] = ref
	}
}

func (m *Manager) downloadConfiguredResources(
	ctx context.Context,
	client scraper.HTTPClient,
	meta *model.Metadata,
	downloadKinds []string,
	urlReferer map[string]string,
) {
	if m.resStore == nil {
		return
	}
	want := make(map[string]bool, len(downloadKinds))
	for _, k := range downloadKinds {
		want[strings.ToLower(strings.TrimSpace(k))] = true
	}

	downloadFirst := func(urls []string) *model.Resource {
		for _, u := range urls {
			if u == "" || strings.HasPrefix(u, "derived://") {
				continue
			}
			if res, err := m.resStore.Download(ctx, client, u, urlReferer[u]); err == nil {
				return res
			}
		}
		return nil
	}

	if want["poster"] || want["thumb"] {
		var coverWG sync.WaitGroup
		if want["poster"] {
			coverWG.Add(1)
			go func() {
				defer coverWG.Done()
				downloadFirst(meta.PosterURLs)
			}()
		}
		if want["thumb"] {
			coverWG.Add(1)
			go func() {
				defer coverWG.Done()
				downloadFirst(meta.ThumbURLs)
			}()
		}
		coverWG.Wait()
	}

	// Derive a sharper vertical poster from the high-res cover when the
	// candidate poster is missing or noticeably lower resolution.
	if derivedURL, err := m.resStore.CropPosterURLFromCache(meta); err == nil && derivedURL != "" {
		alreadyFirst := len(meta.PosterURLs) > 0 && meta.PosterURLs[0] == derivedURL
		resource.ApplyDerivedPoster(meta, derivedURL)
		if !alreadyFirst {
			applog.Info("scrape", "%s 已从高清封面自动裁切竖版海报", meta.Number)
		}
	}
	if want["extrafanart"] {
		const maxStillConcurrency = 4
		sem := make(chan struct{}, maxStillConcurrency)
		var stillWG sync.WaitGroup
		for _, stills := range meta.Extrafanart {
			for _, u := range stills {
				if ctx.Err() != nil {
					break
				}
				stillWG.Add(1)
				go func(imgURL string) {
					defer stillWG.Done()
					select {
					case sem <- struct{}{}:
						defer func() { <-sem }()
					case <-ctx.Done():
						return
					}
					_, _ = m.resStore.Download(ctx, client, imgURL, urlReferer[imgURL])
				}(u)
			}
			break
		}
		stillWG.Wait()
	}
}
