package organize

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gorm.io/gorm"

	"magpie/internal/core/config"
	"magpie/internal/core/parsing"
	"magpie/internal/core/resource"
	"magpie/internal/model"
)

type OrganizeResult struct {
	SourcePath      string `json:"sourcePath"`
	TargetPath      string `json:"targetPath"`
	NFOPath         string `json:"nfoPath"`
	SubtitlesMoved  int    `json:"subtitlesMoved"`
	ResourcesCopied int    `json:"resourcesCopied"`
}

type Organizer struct {
	db       *gorm.DB
	resStore *resource.Store
	dataDir  string
}

func NewOrganizer(db *gorm.DB, resStore *resource.Store, dataDir string) *Organizer {
	return &Organizer{
		db:       db,
		resStore: resStore,
		dataDir:  dataDir,
	}
}

func (o *Organizer) PreviewPath(mf *model.MediaFile, meta *model.Metadata, lib *model.Library) (string, error) {
	if mf == nil || meta == nil || lib == nil {
		return "", fmt.Errorf("missing media file, metadata, or library")
	}
	fi := parsing.ParseFileInfo(mf.Path, lib.SubtitleExts)
	ext := filepath.Ext(mf.Path)
	if lib.MoveMode == "strm" {
		ext = ".strm"
	}
	tctx := BuildContext(meta, mf, fi, ext)
	return ResolveTargetPath(lib.RootPath, lib.VideoTemplate, tctx, ext)
}

func samePath(a, b string) bool {
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return strings.EqualFold(absA, absB)
}

func placeFile(src, dst, mode string) error {
	if samePath(src, dst) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}

	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", "move":
		if err := os.Rename(src, dst); err == nil {
			return nil
		}
		// Cross-device fallback: copy then remove.
		if err := copyRawFile(src, dst); err != nil {
			return err
		}
		return os.Remove(src)
	case "copy":
		return copyRawFile(src, dst)
	case "hardlink":
		_ = os.Remove(dst)
		return os.Link(src, dst)
	case "symlink":
		_ = os.Remove(dst)
		return os.Symlink(src, dst)
	case "strm":
		return os.WriteFile(dst, []byte(src+"\n"), 0o644)
	default:
		return fmt.Errorf("unsupported move mode: %s", mode)
	}
}

func collectBadges(mf *model.MediaFile, meta *model.Metadata) []string {
	var badges []string
	if mf.HasSubName || mf.HasExtSub {
		badges = append(badges, "subtitle")
	}
	if meta.ContentType == "uncensored" || mf.Mosaic == "uncensored" {
		badges = append(badges, "uncensored")
	}
	if mf.Mosaic == "cracked" {
		badges = append(badges, "cracked")
	}
	if mf.Mosaic == "leaked" {
		badges = append(badges, "leaked")
	}
	if mf.Definition != "" {
		badges = append(badges, mf.Definition)
	}
	return badges
}

func (o *Organizer) resolveCachedDiskPath(urls []string) string {
	if o.resStore == nil || o.db == nil || len(urls) == 0 {
		return ""
	}
	var rows []model.Resource
	if err := o.db.Where("url IN ?", urls).Find(&rows).Error; err != nil {
		return ""
	}
	byURL := make(map[string]string, len(rows))
	for _, r := range rows {
		byURL[r.URL] = r.LocalPath
	}
	for _, u := range urls {
		if rel, ok := byURL[u]; ok && rel != "" {
			if abs, err := o.resStore.ResolveSafePath(rel); err == nil {
				if info, sErr := os.Stat(abs); sErr == nil && !info.IsDir() {
					return abs
				}
			}
		}
	}
	return ""
}

// OrganizeFile moves/copies/links a bound MediaFile to its template destination,
// relocates matching external subtitles, writes Emby/Jellyfin NFO, and exports cached artwork.
func (o *Organizer) OrganizeFile(_ context.Context, mf *model.MediaFile, meta *model.Metadata, lib *model.Library, cfg config.Config) (*OrganizeResult, error) {
	if mf.MetadataID == nil {
		return nil, fmt.Errorf("视频文件尚未关联元数据，无法整理")
	}
	if _, err := os.Stat(mf.Path); err != nil {
		return nil, fmt.Errorf("源视频文件不存在: %w", err)
	}

	// Discover matching external subtitles BEFORE moving the video.
	subtitles := parsing.FindMatchingSubtitles(mf.Path, lib.SubtitleExts)

	targetPath, err := o.PreviewPath(mf, meta, lib)
	if err != nil {
		return nil, err
	}

	if err := placeFile(mf.Path, targetPath, lib.MoveMode); err != nil {
		return nil, fmt.Errorf("放置视频文件失败: %w", err)
	}

	targetDir := filepath.Dir(targetPath)
	subMode := lib.MoveMode
	if subMode == "strm" {
		subMode = "copy"
	}
	subsMoved := 0
	for _, subSrc := range subtitles {
		subDst := filepath.Join(targetDir, filepath.Base(subSrc))
		if err := placeFile(subSrc, subDst, subMode); err == nil {
			subsMoved++
		}
	}

	res := &OrganizeResult{
		SourcePath:     mf.Path,
		TargetPath:     targetPath,
		SubtitlesMoved: subsMoved,
	}

	if lib.WriteNFO {
		nfoBytes, err := GenerateNFO(meta)
		if err != nil {
			return nil, fmt.Errorf("生成 NFO 失败: %w", err)
		}
		videoStem := strings.TrimSuffix(filepath.Base(targetPath), filepath.Ext(targetPath))
		nfoPath := filepath.Join(targetDir, videoStem+".nfo")
		if err := os.WriteFile(nfoPath, nfoBytes, 0o644); err != nil {
			return nil, fmt.Errorf("写入 NFO 失败: %w", err)
		}
		res.NFOPath = nfoPath
	}

	// Export cached images from resource store.
	copySet := make(map[string]bool, len(lib.CopyResources))
	for _, c := range lib.CopyResources {
		copySet[strings.ToLower(strings.TrimSpace(c))] = true
	}
	badges := collectBadges(mf, meta)
	customWmDir := filepath.Join(o.dataDir, "watermarks")

	if copySet["poster"] {
		if src := o.resolveCachedDiskPath(meta.PosterURLs); src != "" {
			if err := ApplyWatermarks(src, filepath.Join(targetDir, "poster.jpg"), badges, cfg.Watermark, customWmDir); err == nil {
				res.ResourcesCopied++
			}
		}
	}
	if copySet["thumb"] {
		if src := o.resolveCachedDiskPath(meta.ThumbURLs); src != "" {
			if err := ApplyWatermarks(src, filepath.Join(targetDir, "thumb.jpg"), badges, cfg.Watermark, customWmDir); err == nil {
				res.ResourcesCopied++
			}
			// fanart.jpg is the clean unwatermarked cover copy for Emby/Jellyfin backdrop.
			if err := copyRawFile(src, filepath.Join(targetDir, "fanart.jpg")); err == nil {
				res.ResourcesCopied++
			}
		}
	}
	if copySet["extrafanart"] {
		for _, stills := range meta.Extrafanart {
			idx := 1
			for _, u := range stills {
				if src := o.resolveCachedDiskPath([]string{u}); src != "" {
					dst := filepath.Join(targetDir, "extrafanart", fmt.Sprintf("%d.jpg", idx))
					if err := copyRawFile(src, dst); err == nil {
						res.ResourcesCopied++
						idx++
					}
				}
			}
			break
		}
	}

	// Update MediaFile path and status in DB (unless strm left original untouched).
	newPath := mf.Path
	if lib.MoveMode != "strm" && lib.MoveMode != "copy" {
		newPath = targetPath
	}
	mf.Path = newPath
	mf.PathKey = parsing.NormalizePathKey(newPath)
	mf.Status = "organized"
	if err := o.db.Model(&model.MediaFile{}).Where("id = ?", mf.ID).Updates(map[string]any{
		"path":     mf.Path,
		"path_key": mf.PathKey,
		"status":   mf.Status,
	}).Error; err != nil {
		return nil, fmt.Errorf("更新文件索引失败: %w", err)
	}

	return res, nil
}
