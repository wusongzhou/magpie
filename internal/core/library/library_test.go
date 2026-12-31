package library

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"magpie/internal/core/db"
	"magpie/internal/model"
)

func TestScanLibraryAutoLinkAndPrune(t *testing.T) {
	tmpDir := t.TempDir()
	libRoot := filepath.Join(tmpDir, "downloads")
	if err := os.MkdirAll(libRoot, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	gormDB, err := db.Open(filepath.Join(tmpDir, "magpie.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close(gormDB) })

	// Pre-existing metadata (先囤元数据，后下视频).
	meta := model.Metadata{Number: "SSIS-001", ContentType: "censored", Title: "Pre-existing"}
	gormDB.Create(&meta)

	lib := model.Library{
		Name:              "Downloads",
		RootPath:          libRoot,
		Automation:        "scrape",
		MinFileSize:       10,
		BlacklistPatterns: []string{`(?i)sample`},
		SubtitleExts:      []string{".srt"},
	}
	gormDB.Create(&lib)

	// Valid video matching pre-existing metadata + matching subtitle.
	v1 := filepath.Join(libRoot, "SSIS-001-1080p.mp4")
	_ = os.WriteFile(v1, []byte("0123456789abcdef"), 0o644)
	_ = os.WriteFile(filepath.Join(libRoot, "SSIS-001.srt"), []byte("sub"), 0o644)

	// Valid video WITHOUT existing metadata -> should queue scrape.
	v2 := filepath.Join(libRoot, "ABP-999.mp4")
	_ = os.WriteFile(v2, []byte("0123456789abcdef"), 0o644)

	// Filtered out: too small + blacklisted sample.
	_ = os.WriteFile(filepath.Join(libRoot, "TINY-001.mp4"), []byte("123"), 0o644)
	_ = os.WriteFile(filepath.Join(libRoot, "SSIS-002-sample.mp4"), []byte("0123456789abcdef"), 0o644)

	var scrapedNumbers []string
	scanner := NewScanner(
		gormDB,
		func(number string, _ []string, _ bool) (*model.Task, error) {
			scrapedNumbers = append(scrapedNumbers, number)
			return &model.Task{ID: 1}, nil
		},
		nil,
		nil,
	)

	res, err := scanner.ScanLibrary(context.Background(), lib)
	if err != nil {
		t.Fatalf("ScanLibrary failed: %v", err)
	}
	if res.Added != 2 || res.Linked != 1 || res.QueuedScrape != 1 {
		t.Fatalf("unexpected scan result: %+v", res)
	}
	if len(scrapedNumbers) != 1 || scrapedNumbers[0] != "ABP-999" {
		t.Fatalf("expected ABP-999 queued for scrape, got %+v", scrapedNumbers)
	}

	// Verify SSIS-001 was linked to pre-existing metadata with HasExtSub=true.
	var mf model.MediaFile
	if err := gormDB.Where("path = ?", v1).First(&mf).Error; err != nil {
		t.Fatalf("query v1: %v", err)
	}
	if mf.MetadataID == nil || *mf.MetadataID != meta.ID || !mf.HasExtSub || mf.Definition != "1080p" {
		t.Fatalf("unexpected v1 MediaFile: %+v", mf)
	}

	// Remove v2 from disk and rescan -> stale row pruned, metadata untouched.
	_ = os.Remove(v2)
	res2, err := scanner.ScanLibrary(context.Background(), lib)
	if err != nil {
		t.Fatalf("rescan failed: %v", err)
	}
	if res2.Removed != 1 {
		t.Fatalf("expected 1 stale row removed, got %+v", res2)
	}
}

func TestWatcherAutoRegistersDroppedFile(t *testing.T) {
	tmpDir := t.TempDir()
	libRoot := filepath.Join(tmpDir, "watch_dir")
	if err := os.MkdirAll(libRoot, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	gormDB, err := db.Open(filepath.Join(tmpDir, "magpie.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close(gormDB) })

	meta := model.Metadata{Number: "MIDV-123", ContentType: "censored", Title: "Watched"}
	gormDB.Create(&meta)

	lib := model.Library{
		Name:       "Watched",
		RootPath:   libRoot,
		Automation: "watch",
	}
	gormDB.Create(&lib)

	doneCh := make(chan struct{}, 1)
	scanner := NewScanner(gormDB, nil, nil, func(eventName string, _ any) {
		if eventName == "library:updated" {
			select {
			case doneCh <- struct{}{}:
			default:
			}
		}
	})

	ctx, cancel := context.WithCancel(context.Background())
	watcher := NewWatcher(gormDB, scanner, 100*time.Millisecond)
	if err := watcher.Start(ctx); err != nil {
		cancel()
		t.Fatalf("watcher.Start failed: %v", err)
	}
	t.Cleanup(func() {
		cancel()
		watcher.Stop()
	})

	// Drop a new video file into watched directory.
	dropped := filepath.Join(libRoot, "MIDV-123-C.mp4")
	if err := os.WriteFile(dropped, []byte("video-content-12345"), 0o644); err != nil {
		t.Fatalf("write dropped video: %v", err)
	}

	select {
	case <-doneCh:
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for watcher to index dropped file")
	}

	var mf model.MediaFile
	if err := gormDB.Where("path = ?", dropped).First(&mf).Error; err != nil {
		t.Fatalf("expected dropped file in DB: %v", err)
	}
	if mf.MetadataID == nil || *mf.MetadataID != meta.ID || !mf.HasSubName {
		t.Fatalf("expected auto-linked with HasSubName=true, got %+v", mf)
	}
}
