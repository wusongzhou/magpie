package resource_test

import (
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"

	"magpie/internal/core/db"
	"magpie/internal/core/resource"
	"magpie/internal/model"
	"gorm.io/gorm"
)

func writeTestImage(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if x < w/2 {
				img.Set(x, y, color.RGBA{R: 20, G: 30, B: 220, A: 255}) // left: blue
			} else {
				img.Set(x, y, color.RGBA{R: 230, G: 40, B: 30, A: 255}) // right: red
			}
		}
	}
	p := filepath.Join(t.TempDir(), "img.jpg")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func saveCachedResource(t *testing.T, gdb *gorm.DB, s *resource.Store, rawURL string, body []byte) *model.Resource {
	t.Helper()
	rel := filepath.ToSlash(filepath.Join("ab", rawURL[len(rawURL)-8:]+".jpg"))
	abs := filepath.Join(s.BaseDir(), filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, body, 0o644); err != nil {
		t.Fatal(err)
	}
	r := model.Resource{URL: rawURL, LocalPath: rel, MimeType: "image/jpeg", Size: int64(len(body))}
	if err := gdb.Create(&r).Error; err != nil {
		t.Fatal(err)
	}
	return &r
}

func TestCropPosterFromCachedCover(t *testing.T) {
	tmp := t.TempDir()
	gormDB, err := db.Open(filepath.Join(tmp, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close(gormDB) }()

	s, err := resource.NewStore(tmp, gormDB)
	if err != nil {
		t.Fatal(err)
	}

	coverBody := writeTestImage(t, 800, 538)
	saveCachedResource(t, gormDB, s, "https://example.com/cover_b.jpg", coverBody)
	posterBody := writeTestImage(t, 147, 200)
	saveCachedResource(t, gormDB, s, "https://example.com/thumb.jpg", posterBody)

	meta := model.Metadata{
		Number:      "TEST-001",
		ContentType: "censored",
		PosterURLs:  []string{"https://example.com/thumb.jpg"},
		ThumbURLs:   []string{"https://example.com/cover_b.jpg"},
	}

	derivedURL, err := s.CropPosterURLFromCache(&meta)
	if err != nil {
		t.Fatalf("CropPosterURLFromCache failed: %v", err)
	}
	if derivedURL == "" {
		t.Fatal("expected a derived poster URL for low-res poster")
	}
	resource.ApplyDerivedPoster(&meta, derivedURL)

	lookup := s.LookupLocalURLs(meta.PosterURLs)
	localRel := lookup[derivedURL]
	if localRel == "" {
		t.Fatalf("LookupLocalURLs did not resolve derived URL %q", derivedURL)
	}
	abs, err := s.ResolveSafePath(localRel[len(resource.RoutePrefix):])
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(abs)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cropped, _, err := image.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	b := cropped.Bounds()
	ratio := float64(resource.DefaultPosterCropRatio)
	wantW := int(538 * ratio)
	if b.Dx() != wantW || b.Dy() != 538 {
		t.Fatalf("unexpected cropped size: got %dx%d, want %dx538", b.Dx(), b.Dy(), wantW)
	}
	// Center of the crop should be inside the red right half of the cover.
	r, g, bl, _ := cropped.At(b.Min.X+b.Dx()/2, b.Min.Y+b.Dy()/2).RGBA()
	if r < 0x8000 || g > 0x5000 || bl > 0x5000 {
		t.Fatalf("expected red right-half color, got r=%d g=%d b=%d", r, g, bl)
	}

	// Idempotency: second call reuses the same derived resource.
	derivedURL2, err := s.CropPosterURLFromCache(&meta)
	if err != nil || derivedURL2 != derivedURL {
		t.Fatalf("expected idempotent derived URL, got %q vs %q (err=%v)", derivedURL2, derivedURL, err)
	}

	// Non-JAV content type should not auto-crop.
	fc2 := model.Metadata{ContentType: "fc2", ThumbURLs: meta.ThumbURLs, PosterURLs: []string{"https://example.com/thumb.jpg"}}
	if u, err := s.CropPosterURLFromCache(&fc2); err != nil || u != "" {
		t.Fatalf("expected no crop for fc2 type, got %q err=%v", u, err)
	}

	// High-res poster (>=90% of cover height) should skip cropping.
	bigPosterBody := writeTestImage(t, 400, 560)
	saveCachedResource(t, gormDB, s, "https://example.com/big_thumb.jpg", bigPosterBody)
	hiRes := model.Metadata{
		ContentType: "censored",
		ThumbURLs:   []string{"https://example.com/cover_b.jpg"},
		PosterURLs:  []string{"https://example.com/big_thumb.jpg"},
	}
	if u, err := s.CropPosterURLFromCache(&hiRes); err != nil || u != "" {
		t.Fatalf("expected skip when poster already high-res, got %q err=%v", u, err)
	}
}

func TestShouldCropPosterRules(t *testing.T) {
	cases := []struct {
		cw, ch, pw, ph int
		want           bool
	}{
		{800, 538, 0, 0, true},       // missing local poster
		{800, 538, 147, 200, true},   // tiny poster
		{800, 538, 380, 480, true},   // 480 < 0.9*538
		{800, 538, 380, 500, false},  // 500 >= 0.9*538
		{0, 0, 100, 100, false},      // unknown cover size
	}
	for i, c := range cases {
		got := resource.ShouldCropPoster(c.cw, c.ch, c.pw, c.ph, resource.PosterCropSkipRatio)
		if got != c.want {
			t.Errorf("case %d (%d): got %v, want %v", i, c.cw, got, c.want)
		}
	}
}
