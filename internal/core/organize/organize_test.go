package organize

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"magpie/internal/core/config"
	"magpie/internal/core/db"
	"magpie/internal/core/resource"
	"magpie/internal/model"
)

func TestRenderRelativePathAndEscapeGuard(t *testing.T) {
	ctx := TemplateContext{
		Number: "SSIS-001",
		Studio: "S1 NO.1 STYLE...",
		Actor:  "Actor:A?",
		Sub:    "C",
		CD:     "",
	}
	rel, err := RenderRelativePath("{studio}/{number}/{number}[-CD{cd?}][-{sub?}]", ctx, ".mp4")
	if err != nil {
		t.Fatalf("RenderRelativePath failed: %v", err)
	}
	want := filepath.Join("S1 NO.1 STYLE", "SSIS-001", "SSIS-001-C.mp4")
	if rel != want {
		t.Fatalf("got %q, want %q", rel, want)
	}

	if _, err := RenderRelativePath("../escape/{number}", ctx, ".mp4"); err == nil {
		t.Fatalf("expected traversal template to be rejected")
	}
}

func TestGenerateNFO(t *testing.T) {
	meta := &model.Metadata{
		Number:      "SSIS-001",
		Title:       "Sample Movie",
		ReleaseDate: "2024-03-15",
		Runtime:     120,
		Studio:      "S1",
		Director:    "Dir A",
		Actors:      []string{"Actor 1", "Actor 2"},
		Tags:        []string{"HD", "Drama"},
		Scores:      map[string]float64{"javdb": 8.5},
	}
	xmlBytes, err := GenerateNFO(meta)
	if err != nil {
		t.Fatalf("GenerateNFO failed: %v", err)
	}
	xmlStr := string(xmlBytes)
	for _, want := range []string{
		"<movie>",
		"<title>SSIS-001 Sample Movie</title>",
		"<num>SSIS-001</num>",
		"<year>2024</year>",
		"<rating>8.50</rating>",
		"<name>Actor 1</name>",
		"<tag>HD</tag>",
		"<genre>HD</genre>",
		"<mpaa>JP-18+</mpaa>",
	} {
		if !strings.Contains(xmlStr, want) {
			t.Fatalf("NFO missing %q:\n%s", want, xmlStr)
		}
	}
}

func createSamplePNG(t *testing.T, path string, w, h int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 40, G: 80, B: 120, A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create png: %v", err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatalf("encode png: %v", err)
	}
	_ = f.Close()
}

func TestOrganizeFileEndToEndWithWatermark(t *testing.T) {
	tmpDir := t.TempDir()
	dataDir := filepath.Join(tmpDir, "data")
	libRoot := filepath.Join(tmpDir, "lib")
	if err := os.MkdirAll(libRoot, 0o755); err != nil {
		t.Fatalf("mkdir libRoot: %v", err)
	}

	gormDB, err := db.Open(filepath.Join(dataDir, "magpie.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close(gormDB) })

	resStore, err := resource.NewStore(dataDir, gormDB)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	// Seed cached poster & thumb in resource store.
	posterRel := "aa/poster.png"
	thumbRel := "bb/thumb.png"
	posterDisk := filepath.Join(resStore.BaseDir(), filepath.FromSlash(posterRel))
	thumbDisk := filepath.Join(resStore.BaseDir(), filepath.FromSlash(thumbRel))
	createSamplePNG(t, posterDisk, 400, 600)
	createSamplePNG(t, thumbDisk, 800, 538)

	gormDB.Create(&model.Resource{URL: "https://example/poster.png", LocalPath: posterRel, MimeType: "image/png"})
	gormDB.Create(&model.Resource{URL: "https://example/thumb.png", LocalPath: thumbRel, MimeType: "image/png"})

	meta := model.Metadata{
		Number:      "SSIS-001",
		ContentType: "censored",
		Title:       "Test Title",
		ReleaseDate: "2024-03-15",
		Studio:      "S1",
		Actors:      []string{"Actor A"},
		PosterURLs:  []string{"https://example/poster.png"},
		ThumbURLs:   []string{"https://example/thumb.png"},
	}
	gormDB.Create(&meta)

	lib := model.Library{
		Name:          "Main",
		RootPath:      libRoot,
		MoveMode:      "move",
		VideoTemplate: "{studio}/{number}/{number}[-{sub?}]",
		WriteNFO:      true,
		CopyResources: []string{"poster", "thumb"},
		SubtitleExts:  []string{".srt"},
	}
	gormDB.Create(&lib)

	// Create source video + matching subtitle inside library root.
	srcVideo := filepath.Join(libRoot, "SSIS-001-4K.mp4")
	srcSub := filepath.Join(libRoot, "SSIS-001.zh.srt")
	_ = os.WriteFile(srcVideo, []byte("fake-video-bytes"), 0o644)
	_ = os.WriteFile(srcSub, []byte("1\n00:00:01,000 --> 00:00:02,000\nHi\n"), 0o644)

	mf := model.MediaFile{
		LibraryID:  lib.ID,
		MetadataID: &meta.ID,
		Path:       srcVideo,
		PathKey:    strings.ToLower(filepath.ToSlash(srcVideo)),
		Definition: "4k",
		HasExtSub:  true,
		Status:     "linked",
	}
	gormDB.Create(&mf)

	org := NewOrganizer(gormDB, resStore, dataDir)
	cfg := config.DefaultConfig()
	cfg.Watermark.Enabled = true

	res, err := org.OrganizeFile(context.Background(), &mf, &meta, &lib, cfg)
	if err != nil {
		t.Fatalf("OrganizeFile failed: %v", err)
	}

	expectedDir := filepath.Join(libRoot, "S1", "SSIS-001")
	expectedVideo := filepath.Join(expectedDir, "SSIS-001-C.mp4")
	if res.TargetPath != expectedVideo {
		t.Fatalf("TargetPath = %q, want %q", res.TargetPath, expectedVideo)
	}
	if res.SubtitlesMoved != 1 || res.ResourcesCopied != 3 {
		t.Fatalf("unexpected organize counts: %+v", res)
	}

	for _, checkPath := range []string{
		expectedVideo,
		filepath.Join(expectedDir, "SSIS-001-C.nfo"),
		filepath.Join(expectedDir, "SSIS-001.zh.srt"),
		filepath.Join(expectedDir, "poster.jpg"),
		filepath.Join(expectedDir, "thumb.jpg"),
		filepath.Join(expectedDir, "fanart.jpg"),
	} {
		info, err := os.Stat(checkPath)
		if err != nil || info.Size() == 0 {
			t.Fatalf("expected non-empty output file %s: err=%v", checkPath, err)
		}
	}

	if mf.Status != "organized" || mf.Path != expectedVideo {
		t.Fatalf("expected MediaFile updated in DB, got status=%s path=%s", mf.Status, mf.Path)
	}

	// Verify PreviewPath respects OutputDir when configured.
	outDir := filepath.Join(tmpDir, "organized_out")
	lib.OutputDir = outDir
	preview, err := org.PreviewPath(&mf, &meta, &lib)
	if err != nil {
		t.Fatalf("PreviewPath with OutputDir failed: %v", err)
	}
	wantPreview := filepath.Join(outDir, "S1", "SSIS-001", "SSIS-001-C.mp4")
	if preview != wantPreview {
		t.Fatalf("PreviewPath with OutputDir = %q, want %q", preview, wantPreview)
	}
}
