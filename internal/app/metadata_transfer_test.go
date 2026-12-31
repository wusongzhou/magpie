package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"magpie/internal/core/db"
	"magpie/internal/core/resource"
	"magpie/internal/model"
)

func newTransferTestService(t *testing.T) (*MetadataService, *resource.Store) {
	t.Helper()
	tmpDir := t.TempDir()
	gormDB, err := db.Open(filepath.Join(tmpDir, "magpie.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close(gormDB) })
	resStore, err := resource.NewStore(tmpDir, gormDB)
	if err != nil {
		t.Fatalf("resource.NewStore: %v", err)
	}
	return NewMetadataService(gormDB, resStore), resStore
}

func TestMetadataExportImportRoundTrip(t *testing.T) {
	svc, _ := newTransferTestService(t)

	m1 := model.Metadata{
		Number:        "SSIS-001",
		ContentType:   "censored",
		Title:         "原始标题",
		OriginalTitle: "Original Title",
		ReleaseDate:   "2024-01-02",
		Runtime:       120,
		Plot:          "简介",
		Studio:        "S1",
		Publisher:     "P",
		Series:        "S",
		Director:      "D",
		Actors:        []string{"女优甲"},
		ActorGenders:  map[string]string{"女优甲": "female"},
		Tags:          []string{"剧情"},
		PosterURLs:    []string{"https://img.test/poster.jpg"},
		ThumbURLs:     []string{"https://img.test/thumb.jpg"},
		Extrafanart:   map[string][]string{"javdb": {"https://img.test/1.jpg"}},
		Scores:        map[string]float64{"javdb": 4.5},
		FieldSources:  map[string]string{"title": "manual"},
		LockedFields:  []string{"title"},
		Raw:           map[string]map[string]any{"javdb": {"title": "raw title"}},
	}
	if err := svc.db.Create(&m1).Error; err != nil {
		t.Fatalf("create m1: %v", err)
	}
	if _, err := svc.SetUserTags(m1.ID, []string{"收藏", "精选"}); err != nil {
		t.Fatalf("SetUserTags: %v", err)
	}

	m2 := model.Metadata{
		Number:      "SSIS-001",
		ContentType: "uncensored",
		Title:       "无码版本",
	}
	if err := svc.db.Create(&m2).Error; err != nil {
		t.Fatalf("create m2: %v", err)
	}

	exportPath := filepath.Join(t.TempDir(), "metadata.json")
	SetMetadataTransferDialogs(svc, func() (string, error) {
		return exportPath, nil
	}, nil)

	exp, err := svc.ExportMetadata()
	if err != nil {
		t.Fatalf("ExportMetadata: %v", err)
	}
	if exp == nil || exp.Count != 2 || exp.File != exportPath {
		t.Fatalf("unexpected export result: %+v", exp)
	}
	data, err := os.ReadFile(exportPath)
	if err != nil {
		t.Fatalf("read export: %v", err)
	}
	var payload metadataExportPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatalf("unmarshal export: %v", err)
	}
	if payload.Format != metadataExportFormat || payload.Version != metadataExportVersion {
		t.Fatalf("unexpected export header: %+v", payload)
	}

	if err := svc.db.Delete(&m2).Error; err != nil {
		t.Fatalf("delete m2: %v", err)
	}
	if err := svc.db.Model(&m1).Update("title", "被修改的标题").Error; err != nil {
		t.Fatalf("update m1: %v", err)
	}

	SetMetadataTransferDialogs(svc, nil, func() (string, error) {
		return exportPath, nil
	})
	res, err := svc.ImportMetadata()
	if err != nil {
		t.Fatalf("ImportMetadata: %v", err)
	}
	if res == nil || res.Total != 2 || res.Added != 1 || res.Updated != 1 || res.Skipped != 0 {
		t.Fatalf("unexpected import result: %+v", res)
	}

	var restored model.Metadata
	if err := svc.db.Where("number = ? AND content_type = ?", "SSIS-001", "censored").First(&restored).Error; err != nil {
		t.Fatalf("find restored m1: %v", err)
	}
	if restored.Title != "原始标题" || restored.OriginalTitle != "Original Title" || restored.Runtime != 120 {
		t.Fatalf("restored fields mismatch: %+v", restored)
	}
	if len(restored.Actors) != 1 || restored.Actors[0] != "女优甲" {
		t.Fatalf("restored actors mismatch: %+v", restored.Actors)
	}
	if restored.ActorGenders["女优甲"] != "female" {
		t.Fatalf("restored actor genders mismatch: %+v", restored.ActorGenders)
	}
	if restored.FieldSources["title"] != "manual" || len(restored.LockedFields) == 0 {
		t.Fatalf("restored manual locks mismatch: %+v / %+v", restored.FieldSources, restored.LockedFields)
	}
	if restored.Extrafanart["javdb"][0] != "https://img.test/1.jpg" || restored.Scores["javdb"] != 4.5 {
		t.Fatalf("restored extra data mismatch: %+v / %+v", restored.Extrafanart, restored.Scores)
	}
	if restored.Raw["javdb"]["title"] != "raw title" {
		t.Fatalf("restored raw mismatch: %+v", restored.Raw)
	}
	tags := svc.loadUserTagsForIDs([]uint{restored.ID})[restored.ID]
	if strings.Join(tags, ",") != "收藏,精选" {
		t.Fatalf("restored user tags mismatch: %v", tags)
	}

	var newVariant model.Metadata
	if err := svc.db.Where("number = ? AND content_type = ?", "SSIS-001", "uncensored").First(&newVariant).Error; err != nil {
		t.Fatalf("find imported m2: %v", err)
	}
	if newVariant.Title != "无码版本" {
		t.Fatalf("imported variant title mismatch: %+v", newVariant)
	}
}

func TestMetadataImportSkipsBlankAndRejectsBadFiles(t *testing.T) {
	svc, _ := newTransferTestService(t)
	dir := t.TempDir()

	badVersion := filepath.Join(dir, "bad-version.json")
	if err := os.WriteFile(badVersion, []byte(`{"format":"magpie.metadata.export","version":99,"entries":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	SetMetadataTransferDialogs(svc, nil, func() (string, error) { return badVersion, nil })
	if _, err := svc.ImportMetadata(); err == nil {
		t.Fatalf("expected version validation error")
	}

	badJSON := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(badJSON, []byte(`{not json`), 0o644); err != nil {
		t.Fatal(err)
	}
	SetMetadataTransferDialogs(svc, nil, func() (string, error) { return badJSON, nil })
	if _, err := svc.ImportMetadata(); err == nil {
		t.Fatalf("expected JSON parse error")
	}

	withBlank := filepath.Join(dir, "blank.json")
	payload, _ := json.Marshal(metadataExportPayload{
		Format:  metadataExportFormat,
		Version: metadataExportVersion,
		Entries: []metadataExportEntry{
			{Number: "  ", Title: "ignored"},
			{Number: "ABP-123", ContentType: "", Title: ""},
		},
	})
	if err := os.WriteFile(withBlank, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	SetMetadataTransferDialogs(svc, nil, func() (string, error) { return withBlank, nil })
	res, err := svc.ImportMetadata()
	if err != nil {
		t.Fatalf("ImportMetadata: %v", err)
	}
	if res.Added != 1 || res.Skipped != 1 || res.Total != 2 {
		t.Fatalf("unexpected result: %+v", res)
	}
	var row model.Metadata
	if err := svc.db.Where("number = ?", "ABP-123").First(&row).Error; err != nil {
		t.Fatalf("find abp: %v", err)
	}
	if row.Title != "ABP-123" || row.ContentType == "" {
		t.Fatalf("expected title/contentType defaults, got %+v", row)
	}

	SetMetadataTransferDialogs(svc, func() (string, error) { return "", nil }, func() (string, error) { return "", nil })
	if res, err := svc.ExportMetadata(); err != nil || res != nil {
		t.Fatalf("expected cancelled export to return nil, got %+v / %v", res, err)
	}
	if res, err := svc.ImportMetadata(); err != nil || res != nil {
		t.Fatalf("expected cancelled import to return nil, got %+v / %v", res, err)
	}
}

func TestMetadataImportDoesNotOverwriteDistinctStudioVariant(t *testing.T) {
	svc, _ := newTransferTestService(t)

	existing := model.Metadata{
		Number:      "010124_001",
		ContentType: "uncensored",
		Studio:      "一本道",
		Title:       "一本道原片",
		PosterURLs:  []string{"derived://crop/local.jpg", "https://img.test/1pondo.jpg"},
	}
	if err := svc.db.Create(&existing).Error; err != nil {
		t.Fatalf("create existing: %v", err)
	}

	// Verify export strips machine-local derived:// URLs.
	expPath := filepath.Join(t.TempDir(), "exp.json")
	SetMetadataTransferDialogs(svc, func() (string, error) { return expPath, nil }, nil)
	if _, err := svc.ExportMetadata(); err != nil {
		t.Fatalf("ExportMetadata: %v", err)
	}
	rawBytes, _ := os.ReadFile(expPath)
	if strings.Contains(string(rawBytes), "derived://") {
		t.Fatalf("expected derived:// URLs to be filtered from export: %s", string(rawBytes))
	}

	// Importing same number + same contentType with a different non-empty studio must ADD, not overwrite.
	impPath := filepath.Join(t.TempDir(), "collision.json")
	payload, _ := json.Marshal(metadataExportPayload{
		Format:  metadataExportFormat,
		Version: metadataExportVersion,
		Entries: []metadataExportEntry{
			{
				Number:      "010124_001",
				ContentType: "uncensored",
				Studio:      "パコパコママ",
				Title:       "パコパコママ作品",
			},
		},
	})
	if err := os.WriteFile(impPath, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	SetMetadataTransferDialogs(svc, nil, func() (string, error) { return impPath, nil })
	res, err := svc.ImportMetadata()
	if err != nil {
		t.Fatalf("ImportMetadata: %v", err)
	}
	if res.Added != 1 || res.Updated != 0 {
		t.Fatalf("expected distinct studio to be added (not overwritten), got %+v", res)
	}

	var rows []model.Metadata
	if err := svc.db.Where("number = ?", "010124_001").Order("id ASC").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Studio != "一本道" || rows[1].Studio != "パコパコママ" {
		t.Fatalf("expected both studios preserved, got %+v", rows)
	}
}
