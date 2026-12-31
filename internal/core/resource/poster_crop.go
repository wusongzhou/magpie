package resource

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/image/webp"
	"gorm.io/gorm"

	"magpie/internal/model"
)

const (
	// DefaultPosterCropRatio is the vertical poster width / cover height ratio
	// (matches the right-hand poster box of a horizontal JAV cover sleeve).
	DefaultPosterCropRatio = 0.7
	// PosterCropSkipRatio: skip cropping only when the poster candidate's height
	// is already >= skipRatio * cover height (i.e. poster is not lower-res).
	PosterCropSkipRatio = 0.9
	posterJPEGQuality   = 95

	// DerivedPosterPrefix marks derived (cropped) poster locators stored in PosterURLs.
	DerivedPosterPrefix = "derived://poster-crop/"
)

// IsDerivedPosterURL reports whether u is a locally derived poster locator.
func IsDerivedPosterURL(u string) bool {
	return strings.HasPrefix(u, DerivedPosterPrefix)
}

// IsAutoCropContentType restricts right-side sleeve cropping to horizontal
// JAV cover layouts (censored / uncensored), avoiding FC2/amateur photos.
func IsAutoCropContentType(contentType string) bool {
	switch strings.ToLower(strings.TrimSpace(contentType)) {
	case "censored", "uncensored":
		return true
	default:
		return false
	}
}

// ShouldCropPoster decides whether to crop a poster from the high-res cover.
// coverW/coverH are the cached cover dimensions; posterW/posterH are the
// candidate poster dimensions (0 when no local poster is available).
func ShouldCropPoster(coverW, coverH, posterW, posterH int, skipRatio float64) bool {
	if coverW <= 0 || coverH <= 0 {
		return false
	}
	if posterW <= 0 || posterH <= 0 {
		return true
	}
	if skipRatio <= 0 || skipRatio > 1 {
		skipRatio = PosterCropSkipRatio
	}
	return float64(posterH)/float64(coverH) < skipRatio
}

// ImageDimensions reads image dimensions from a local file header without full decode.
func ImageDimensions(absPath string) (int, int, error) {
	f, err := os.Open(absPath)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return 0, 0, err
	}
	return cfg.Width, cfg.Height, nil
}

// CachedResource returns the cached Resource row for rawURL only if its local file still exists.
func (s *Store) CachedResource(rawURL string) *model.Resource {
	if s == nil || s.db == nil {
		return nil
	}
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" || IsDerivedPosterURL(rawURL) {
		return nil
	}
	var res model.Resource
	if err := s.db.Where("url = ?", rawURL).First(&res).Error; err != nil {
		return nil
	}
	if res.LocalPath == "" {
		return nil
	}
	abs, err := s.ResolveSafePath(res.LocalPath)
	if err != nil {
		return nil
	}
	if info, err := os.Stat(abs); err != nil || info.IsDir() {
		return nil
	}
	return &res
}

// DeriveCroppedPoster crops a vertical poster from the right side of the cached cover.
// The derived asset is content-addressed and cached under its own derived:// locator
// URL in the resources table so LookupLocalURLs resolves it like any cached image.
func (s *Store) DeriveCroppedPoster(coverRes *model.Resource, ratio float64) (*model.Resource, error) {
	if s == nil {
		return nil, errors.New("resource store is nil")
	}
	if coverRes == nil || coverRes.LocalPath == "" {
		return nil, errors.New("cover resource missing")
	}
	if ratio <= 0.1 || ratio >= 1.0 {
		ratio = DefaultPosterCropRatio
	}
	coverAbs, err := s.ResolveSafePath(coverRes.LocalPath)
	if err != nil {
		return nil, err
	}

	identity := coverRes.SHA256
	if identity == "" {
		identity = coverRes.LocalPath
	}
	derivedURL := fmt.Sprintf("%s%s@%.4f", DerivedPosterPrefix, identity, ratio)

	urlMu := s.lockForURL(derivedURL)
	urlMu.Lock()
	defer urlMu.Unlock()

	if s.db != nil {
		var existing model.Resource
		err := s.db.Where("url = ?", derivedURL).First(&existing).Error
		if err == nil && existing.LocalPath != "" {
			if abs, rErr := s.ResolveSafePath(existing.LocalPath); rErr == nil {
				if info, statErr := os.Stat(abs); statErr == nil && !info.IsDir() {
					return &existing, nil
				}
			}
		} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}

	in, err := os.Open(coverAbs)
	if err != nil {
		return nil, fmt.Errorf("open cover image: %w", err)
	}
	defer in.Close()
	src, _, err := decodeImage(in)
	if err != nil {
		return nil, fmt.Errorf("decode cover image: %w", err)
	}

	bounds := src.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return nil, errors.New("cover image has zero dimensions")
	}
	targetW := int(float64(h) * ratio)
	if targetW > w {
		targetW = w
	}
	if targetW < 1 {
		targetW = 1
	}
	left := w - targetW

	// Copy right-hand slice into an opaque canvas for clean JPEG encoding.
	dst := image.NewRGBA(image.Rect(0, 0, targetW, h))
	draw.Draw(dst, dst.Bounds(), &image.Uniform{C: image.Black}, image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), src, image.Pt(bounds.Min.X+left, bounds.Min.Y), draw.Over)

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: posterJPEGQuality}); err != nil {
		return nil, fmt.Errorf("encode cropped poster: %w", err)
	}
	body := buf.Bytes()
	sum := sha256.Sum256(body)
	hashHex := hex.EncodeToString(sum[:])

	relPath := filepath.ToSlash(filepath.Join(hashHex[:2], hashHex+".jpg"))
	absPath, err := s.ResolveSafePath(relPath)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
		return nil, fmt.Errorf("create poster dir: %w", err)
	}
	if err := os.WriteFile(absPath, body, 0o644); err != nil {
		return nil, fmt.Errorf("write cropped poster: %w", err)
	}

	res := model.Resource{
		URL:       derivedURL,
		LocalPath: relPath,
		MimeType:  "image/jpeg",
		Size:      int64(len(body)),
		SHA256:    hashHex,
		Meta:      map[string]any{"derivedFrom": coverRes.URL, "crop": fmt.Sprintf("%.4f", ratio)},
	}

	if s.db != nil {
		var existing model.Resource
		err := s.db.Where("url = ?", derivedURL).First(&existing).Error
		if err == nil {
			res.ID = existing.ID
			if err := s.db.Model(&existing).Updates(map[string]any{
				"local_path": res.LocalPath,
				"mime_type":  res.MimeType,
				"size":       res.Size,
				"sha256":     res.SHA256,
				"meta":       res.Meta,
			}).Error; err != nil {
				return nil, err
			}
		} else if errors.Is(err, gorm.ErrRecordNotFound) {
			if err := s.db.Create(&res).Error; err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}

	return &res, nil
}

func decodeImage(f *os.File) (image.Image, string, error) {
	// image.Decode handles jpeg/png/gif via init() registrations.
	img, format, err := image.Decode(f)
	if err == nil {
		return img, format, nil
	}
	// Fallback for WebP covers (not registered in stdlib image).
	if _, seekErr := f.Seek(0, 0); seekErr == nil {
		if wimg, wErr := webp.Decode(f); wErr == nil {
			return wimg, "webp", nil
		}
	}
	return nil, "", err
}

// CropPosterURLFromCache derives (or reuses) a vertical poster from the first cached
// horizontal cover on meta when its local poster is missing or lower-res.
// Returns "" when cropping is not applicable (no cached cover, non-JAV type, etc.).
func (s *Store) CropPosterURLFromCache(meta *model.Metadata) (string, error) {
	if s == nil || meta == nil || !IsAutoCropContentType(meta.ContentType) {
		return "", nil
	}
	var coverRes *model.Resource
	for _, u := range meta.ThumbURLs {
		if res := s.CachedResource(u); res != nil {
			coverRes = res
			break
		}
	}
	if coverRes == nil {
		return "", nil
	}
	coverAbs, err := s.ResolveSafePath(coverRes.LocalPath)
	if err != nil {
		return "", err
	}
	cw, ch, err := ImageDimensions(coverAbs)
	if err != nil {
		return "", nil
	}

	var posterRes *model.Resource
	for _, u := range meta.PosterURLs {
		if IsDerivedPosterURL(u) {
			continue
		}
		if res := s.CachedResource(u); res != nil {
			posterRes = res
			break
		}
	}
	pw, ph := 0, 0
	if posterRes != nil {
		if abs, rErr := s.ResolveSafePath(posterRes.LocalPath); rErr == nil {
			pw, ph, _ = ImageDimensions(abs)
		}
	}

	if !ShouldCropPoster(cw, ch, pw, ph, PosterCropSkipRatio) {
		return "", nil
	}
	res, err := s.DeriveCroppedPoster(coverRes, DefaultPosterCropRatio)
	if err != nil {
		return "", err
	}
	return res.URL, nil
}

// ApplyDerivedPoster places the derived poster URL first in meta.PosterURLs
// while keeping original external URLs as fallbacks.
func ApplyDerivedPoster(meta *model.Metadata, derivedURL string) {
	if meta == nil || derivedURL == "" {
		return
	}
	out := []string{derivedURL}
	for _, u := range meta.PosterURLs {
		if IsDerivedPosterURL(u) || u == derivedURL {
			continue
		}
		out = append(out, u)
	}
	meta.PosterURLs = out
}
