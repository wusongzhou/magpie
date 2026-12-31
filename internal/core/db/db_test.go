package db

import (
	"path/filepath"
	"testing"

	"magpie/internal/model"
)

func TestOpenAutoMigrateAndConstraints(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	gormDB, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	t.Cleanup(func() {
		if err := Close(gormDB); err != nil {
			t.Errorf("Close failed: %v", err)
		}
	})

	// 1. JSON serialization round-trip on Metadata.
	meta := model.Metadata{
		Number:       "SSIS-001",
		ContentType:  "censored",
		Title:        "Sample Title",
		Actors:       []string{"Actor A", "Actor B"},
		Tags:         []string{"HD", "Drama"},
		FieldSources: map[string]string{"title": "javbus"},
		LockedFields: []string{"title"},
		Raw: map[string]map[string]any{
			"javbus": {"title": "Raw Title"},
		},
	}
	if err := gormDB.Create(&meta).Error; err != nil {
		t.Fatalf("create metadata failed: %v", err)
	}

	var got model.Metadata
	if err := gormDB.First(&got, meta.ID).Error; err != nil {
		t.Fatalf("query metadata failed: %v", err)
	}
	if len(got.Actors) != 2 || got.Actors[0] != "Actor A" {
		t.Fatalf("unexpected actors round-trip: %+v", got.Actors)
	}
	if got.FieldSources["title"] != "javbus" || len(got.LockedFields) != 1 {
		t.Fatalf("unexpected json fields: sources=%+v locked=%+v", got.FieldSources, got.LockedFields)
	}
	if got.Raw["javbus"]["title"] != "Raw Title" {
		t.Fatalf("unexpected raw snapshot: %+v", got.Raw)
	}

	// 2. Multiple metadata entries may share the same number (e.g. different studios / censored vs uncensored).
	dup := model.Metadata{Number: "ssis-001", ContentType: "uncensored", Studio: "Other Studio", Title: "Variant"}
	if err := gormDB.Create(&dup).Error; err != nil {
		t.Fatalf("expected same-number variant to succeed, got: %v", err)
	}
	if dup.ID == meta.ID {
		t.Fatalf("expected distinct IDs for same-number variants")
	}

	// 3. Decoupled MediaFile (MetadataID == nil allowed).
	lib := model.Library{Name: "Downloads", RootPath: filepath.Join(tmpDir, "dl")}
	if err := gormDB.Create(&lib).Error; err != nil {
		t.Fatalf("create library failed: %v", err)
	}
	mf := model.MediaFile{
		LibraryID:  lib.ID,
		MetadataID: nil,
		Path:       filepath.Join(tmpDir, "dl", "unknown.mp4"),
		PathKey:    "unknown.mp4",
		Status:     "pending",
	}
	if err := gormDB.Create(&mf).Error; err != nil {
		t.Fatalf("create unlinked media_file failed: %v", err)
	}
	if mf.MetadataID != nil {
		t.Fatalf("expected nil MetadataID, got %v", mf.MetadataID)
	}
}
