package app

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"magpie/internal/core/aggregate"
	"magpie/internal/core/config"
	"magpie/internal/core/db"
	"magpie/internal/core/organize"
	"magpie/internal/core/resource"
	"magpie/internal/core/scraper"
	"magpie/internal/core/scraper/sites"
	"magpie/internal/core/task"
	"magpie/internal/model"
)

func strPtr(s string) *string { return &s }

func TestServicesEndToEnd(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "magpie.db")
	gormDB, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("db.Open failed: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close(gormDB)
	})

	cfg, cfgPath, err := config.LoadOrCreate(tmpDir)
	if err != nil {
		t.Fatalf("config.LoadOrCreate failed: %v", err)
	}
	resStore, err := resource.NewStore(tmpDir, gormDB)
	if err != nil {
		t.Fatalf("resource.NewStore failed: %v", err)
	}

	sysSvc := NewSystemService(gormDB, resStore, tmpDir, dbPath)
	metaSvc := NewMetadataService(gormDB, resStore)
	actorSvc := NewActorService(gormDB, resStore)
	settingsSvc := NewSettingsService(cfg, cfgPath)
	reg := scraper.NewRegistry(sites.All()...)
	org := organize.NewOrganizer(gormDB, resStore, tmpDir)
	taskMgr := task.NewManager(gormDB, reg, resStore, settingsSvc.GetConfig, nil, nil)
	libSvc := NewLibraryService(gormDB, taskMgr, nil, org)
	scrapeSvc := NewScrapeService(gormDB, reg, taskMgr, metaSvc, settingsSvc.GetConfig)

	if len(scrapeSvc.ListSites()) != 26 {
		t.Fatalf("expected 26 built-in sites, got %d", len(scrapeSvc.ListSites()))
	}

	tpdbCheck, err := scrapeSvc.TestSite("theporndb")
	if err != nil {
		t.Fatalf("TestSite(theporndb) returned unexpected error: %v", err)
	}
	if tpdbCheck.OK || tpdbCheck.Message != "未配置 API Token" {
		t.Fatalf("expected unconfigured token result for theporndb, got %+v", tpdbCheck)
	}

	batchChecks, err := scrapeSvc.TestSites(SiteCheckRequest{
		Sites:        []string{"theporndb"},
		UseOverrides: true,
		SiteTokens:   map[string]string{},
	})
	if err != nil || len(batchChecks) != 1 || batchChecks[0].OK {
		t.Fatalf("unexpected TestSites result: len=%d err=%v res=%+v", len(batchChecks), err, batchChecks)
	}

	info := sysSvc.GetAppInfo()
	if info.Name != "Magpie" || info.Version != AppVersion {
		t.Fatalf("unexpected app info: %+v", info)
	}

	created, err := metaSvc.CreateStub("ABP-123")
	if err != nil {
		t.Fatalf("CreateStub failed: %v", err)
	}
	if _, err := metaSvc.CreateStub("abp-123"); err == nil {
		t.Fatalf("expected duplicate case-insensitive stub to fail")
	}

	// UpdateFields auto-locks edited fields and syncs Actor entities.
	actors := []string{"Alice", "Alice Alias"}
	updatedDetail, err := metaSvc.UpdateFields(created.ID, UpdateMetadataRequest{
		Title:  strPtr("手动修订标题"),
		Studio: strPtr("Prestige"),
		Actors: &actors,
	})
	if err != nil {
		t.Fatalf("UpdateFields failed: %v", err)
	}
	if updatedDetail.Item.Title != "手动修订标题" || updatedDetail.Item.FieldSources[aggregate.FieldTitle] != "manual" {
		t.Fatalf("unexpected updated item: %+v", updatedDetail.Item)
	}
	if len(updatedDetail.Item.LockedFields) != 3 {
		t.Fatalf("expected 3 auto-locked fields, got %+v", updatedDetail.Item.LockedFields)
	}

	// Actor filter matches exact actor names stored in the JSON column.
	byActor, err := metaSvc.List(MetadataListRequest{Actor: "Alice"})
	if err != nil || byActor.Total != 1 || len(byActor.Items) != 1 {
		t.Fatalf("expected 1 metadata for actor Alice, got total=%d items=%d err=%v", byActor.Total, len(byActor.Items), err)
	}
	partialActor, err := metaSvc.List(MetadataListRequest{Actor: "Ali"})
	if err != nil || partialActor.Total != 0 {
		t.Fatalf("expected partial actor name not to match, got total=%d err=%v", partialActor.Total, err)
	}

	// Favorite & UserTags round-trip.
	fav, err := metaSvc.ToggleFavorite(created.ID)
	if err != nil || !fav {
		t.Fatalf("ToggleFavorite failed: err=%v fav=%v", err, fav)
	}
	tagged, err := metaSvc.SetUserTags(created.ID, []string{"收藏", "精选"})
	if err != nil || !tagged.Item.IsFavorite || len(tagged.Item.UserTags) != 2 {
		t.Fatalf("SetUserTags failed: err=%v tags=%+v", err, tagged.Item.UserTags)
	}

	// ActorService Merge rewrites Metadata.Actors cleanly.
	actorList, err := actorSvc.List("")
	if err != nil || len(actorList) != 2 {
		t.Fatalf("expected 2 synced actors, got %d (%v)", len(actorList), err)
	}
	if _, err := actorSvc.Merge(actorList[1].ID, actorList[0].ID); err != nil {
		t.Fatalf("ActorService.Merge failed: %v", err)
	}
	afterMerge, _ := actorSvc.List("")
	if len(afterMerge) != 1 || len(afterMerge[0].Aliases) != 1 {
		t.Fatalf("expected 1 merged actor with 1 alias, got %+v", afterMerge)
	}

	// SetLockedFields replaces lock set.
	unlocked, err := metaSvc.SetLockedFields(created.ID, []string{})
	if err != nil || len(unlocked.Item.LockedFields) != 0 {
		t.Fatalf("SetLockedFields failed: err=%v locks=%+v", err, unlocked.Item.LockedFields)
	}

	// LibraryService.Create + seed unlinked MediaFile + BindMediaFile + PreviewOrganizePath.
	libRoot := filepath.Join(tmpDir, "videos")
	lib, err := libSvc.Create(CreateLibraryRequest{
		Name:     "Main",
		RootPath: libRoot,
		WriteNFO: true,
	})
	if err != nil {
		t.Fatalf("LibraryService.Create failed: %v", err)
	}

	mf := model.MediaFile{
		LibraryID: lib.ID,
		Path:      filepath.Join(libRoot, "messy_name.mp4"),
		PathKey:   "messy_name.mp4",
		Status:    "pending",
	}
	if err := gormDB.Create(&mf).Error; err != nil {
		t.Fatalf("seed media_file failed: %v", err)
	}

	bound, err := libSvc.BindMediaFile(mf.ID, "abp-123", false)
	if err != nil {
		t.Fatalf("BindMediaFile failed: %v", err)
	}
	if bound.MetadataID == nil || *bound.MetadataID != created.ID || bound.MetadataNumber != "ABP-123" {
		t.Fatalf("unexpected bound file: %+v", bound)
	}

	preview, err := libSvc.PreviewOrganizePath(mf.ID)
	if err != nil || !strings.Contains(preview, "Alice") || !strings.Contains(preview, "ABP-123.mp4") {
		t.Fatalf("unexpected organize preview: err=%v path=%q", err, preview)
	}

	stats, err := sysSvc.GetDashboardStats()
	if err != nil {
		t.Fatalf("GetDashboardStats failed: %v", err)
	}
	if stats.MetadataCount != 1 || stats.LibraryCount != 1 || stats.MediaFileCount != 1 || stats.UnlinkedFiles != 0 {
		t.Fatalf("unexpected stats: %+v", stats)
	}

	// MetadataService.Delete nullifies linked MediaFile.MetadataID without deleting the file index.
	if err := metaSvc.Delete(created.ID); err != nil {
		t.Fatalf("MetadataService.Delete failed: %v", err)
	}
	var refreshedMF model.MediaFile
	if err := gormDB.First(&refreshedMF, mf.ID).Error; err != nil {
		t.Fatalf("expected media_file to remain after metadata delete: %v", err)
	}
	if refreshedMF.MetadataID != nil || refreshedMF.Status != "pending" {
		t.Fatalf("expected media_file to be unlinked & pending, got metadata_id=%v status=%s", refreshedMF.MetadataID, refreshedMF.Status)
	}

	// LibraryService.Delete cascades deletion of MediaFile rows.
	if err := libSvc.Delete(lib.ID); err != nil {
		t.Fatalf("LibraryService.Delete failed: %v", err)
	}
	var mfCount int64
	gormDB.Model(&model.MediaFile{}).Count(&mfCount)
	if mfCount != 0 {
		t.Fatalf("expected 0 media_files after library delete, got %d", mfCount)
	}

	// SettingsService round-trip including watermark config.
	nextCfg := settingsSvc.GetConfig()
	nextCfg.App.Theme = "dark"
	nextCfg.Watermark.Enabled = true
	nextCfg.Watermark.Position = "bottom-right"
	updated, err := settingsSvc.UpdateConfig(nextCfg)
	if err != nil || updated.App.Theme != "dark" || !updated.Watermark.Enabled || updated.Watermark.Position != "bottom-right" {
		t.Fatalf("SettingsService.UpdateConfig failed: err=%v cfg=%+v", err, updated)
	}

	// Same number multi-entry variants (different studios / censored vs uncensored).
	v1, err := metaSvc.CreateVariant("010124_001", "uncensored", "一本道")
	if err != nil {
		t.Fatalf("CreateVariant v1 failed: %v", err)
	}
	v2, err := metaSvc.CreateVariant("010124_001", "uncensored", "パコパコママ")
	if err != nil {
		t.Fatalf("CreateVariant v2 failed: %v", err)
	}
	if v1.ID == v2.ID {
		t.Fatalf("expected distinct IDs for same-number variants")
	}
	sameList, err := metaSvc.ListByNumber("010124_001")
	if err != nil || len(sameList) != 2 {
		t.Fatalf("ListByNumber expected 2 variants, got len=%d err=%v", len(sameList), err)
	}
}

type mockProbeHTTPClient struct {
	lastUA string
	resp   *scraper.HTTPResponse
}

func (m *mockProbeHTTPClient) Get(_ context.Context, _ string, headers map[string]string, _ map[string]string) (*scraper.HTTPResponse, error) {
	m.lastUA = headers["User-Agent"]
	return m.resp, nil
}

func (m *mockProbeHTTPClient) PostForm(_ context.Context, _ string, _ map[string]string, _ map[string]string, _ map[string]string) (*scraper.HTTPResponse, error) {
	return m.resp, nil
}

func (m *mockProbeHTTPClient) PostJSON(_ context.Context, _ string, _ any, _ map[string]string, _ map[string]string) (*scraper.HTTPResponse, error) {
	return m.resp, nil
}

func TestScrapeServiceUserAgentAndCloudflare(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "magpie.db")
	gormDB, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("db.Open failed: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close(gormDB)
	})

	cfg, cfgPath, err := config.LoadOrCreate(tmpDir)
	if err != nil {
		t.Fatalf("config.LoadOrCreate failed: %v", err)
	}
	resStore, err := resource.NewStore(tmpDir, gormDB)
	if err != nil {
		t.Fatalf("resource.NewStore failed: %v", err)
	}

	settingsSvc := NewSettingsService(cfg, cfgPath)
	metaSvc := NewMetadataService(gormDB, resStore)
	reg := scraper.NewRegistry(sites.All()...)
	taskMgr := task.NewManager(gormDB, reg, resStore, settingsSvc.GetConfig, nil, nil)
	scrapeSvc := NewScrapeService(gormDB, reg, taskMgr, metaSvc, settingsSvc.GetConfig)

	mockClient := &mockProbeHTTPClient{
		resp: &scraper.HTTPResponse{
			StatusCode: http.StatusForbidden,
			Headers:    http.Header{"Cf-Mitigated": {"challenge"}, "Server": {"cloudflare"}},
			Body:       []byte("<html><title>Just a moment...</title></html>"),
		},
	}
	SetScrapeServiceHTTPFactory(scrapeSvc, func(_ string, _ int) (scraper.HTTPClient, error) {
		return mockClient, nil
	})

	customUA := "Mozilla/5.0 CustomBrowser/132.0"
	results, err := scrapeSvc.TestSites(SiteCheckRequest{
		Sites:        []string{scraper.SiteJavLibrary},
		UseOverrides: true,
		UserAgent:    customUA,
	})
	if err != nil {
		t.Fatalf("TestSites failed: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if mockClient.lastUA != customUA {
		t.Fatalf("expected mock client to receive User-Agent %q, got %q", customUA, mockClient.lastUA)
	}
	got := results[0]
	if got.OK || got.StatusCode != http.StatusForbidden || !strings.Contains(got.Message, "Cloudflare") {
		t.Fatalf("expected Cloudflare 403 result, got %+v", got)
	}
}
