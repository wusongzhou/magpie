package app

import (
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

	sysSvc := NewSystemService(gormDB, tmpDir, dbPath)
	metaSvc := NewMetadataService(gormDB, resStore)
	settingsSvc := NewSettingsService(cfg, cfgPath)
	reg := scraper.NewRegistry(sites.All()...)
	org := organize.NewOrganizer(gormDB, resStore, tmpDir)
	taskMgr := task.NewManager(gormDB, reg, resStore, settingsSvc.GetConfig, nil, nil)
	libSvc := NewLibraryService(gormDB, taskMgr, nil, org)
	scrapeSvc := NewScrapeService(gormDB, reg, taskMgr, metaSvc, settingsSvc.GetConfig)

	if len(scrapeSvc.ListSites()) != 2 {
		t.Fatalf("expected 2 built-in sites, got %d", len(scrapeSvc.ListSites()))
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

	// UpdateFields auto-locks edited fields.
	updatedDetail, err := metaSvc.UpdateFields(created.ID, UpdateMetadataRequest{
		Title:  strPtr("手动修订标题"),
		Studio: strPtr("Prestige"),
	})
	if err != nil {
		t.Fatalf("UpdateFields failed: %v", err)
	}
	if updatedDetail.Item.Title != "手动修订标题" || updatedDetail.Item.FieldSources[aggregate.FieldTitle] != "manual" {
		t.Fatalf("unexpected updated item: %+v", updatedDetail.Item)
	}
	if len(updatedDetail.Item.LockedFields) != 2 {
		t.Fatalf("expected 2 auto-locked fields, got %+v", updatedDetail.Item.LockedFields)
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
	if err != nil || !strings.Contains(preview, "Prestige") || !strings.Contains(preview, "ABP-123.mp4") {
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
}
