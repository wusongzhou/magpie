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
	"magpie/internal/core/storage"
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

	if storage.IsRemote(*lib) {
		if lib.MoveMode == "strm" {
			outDir := strings.TrimSpace(lib.StrmOutputDir)
			if outDir == "" {
				return "", fmt.Errorf("远程媒体库使用 strm 整理方式时，请先配置本地 STRM 输出目录")
			}
			return ResolveTargetPath(outDir, lib.VideoTemplate, tctx, ext)
		}
		rel, err := RenderRelativePath(lib.VideoTemplate, tctx, ext)
		if err != nil {
			return "", err
		}
		fsBackend, err := storage.OpenForLibrary(*lib)
		if err != nil {
			return "", err
		}
		defer fsBackend.Close()
		return fsBackend.ResolveTargetPath(filepath.ToSlash(rel))
	}

	targetRoot := strings.TrimSpace(lib.OutputDir)
	if targetRoot == "" {
		targetRoot = lib.RootPath
	}
	return ResolveTargetPath(targetRoot, lib.VideoTemplate, tctx, ext)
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
func (o *Organizer) OrganizeFile(ctx context.Context, mf *model.MediaFile, meta *model.Metadata, lib *model.Library, cfg config.Config) (*OrganizeResult, error) {
	if mf.MetadataID == nil {
		return nil, fmt.Errorf("视频文件尚未关联元数据，无法整理")
	}
	if storage.IsRemote(*lib) {
		return o.organizeRemoteFile(ctx, mf, meta, lib, cfg)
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

// organizeRemoteFile handles organizing a WebDAV or SMB media file either by
// generating local .strm + NFO + artwork (MoveMode == "strm") or by moving the
// file on the remote server and uploading NFO + artwork directly over the protocol.
func (o *Organizer) organizeRemoteFile(ctx context.Context, mf *model.MediaFile, meta *model.Metadata, lib *model.Library, cfg config.Config) (*OrganizeResult, error) {
	fsBackend, err := storage.OpenForLibrary(*lib)
	if err != nil {
		return nil, err
	}
	defer fsBackend.Close()

	exists, err := fsBackend.Exists(ctx, mf.Path)
	if err != nil {
		return nil, fmt.Errorf("检查远程视频文件失败: %w", err)
	}
	if !exists {
		return nil, fmt.Errorf("远程视频文件不存在: %s", mf.Path)
	}

	targetPath, err := o.PreviewPath(mf, meta, lib)
	if err != nil {
		return nil, err
	}

	res := &OrganizeResult{
		SourcePath: mf.Path,
		TargetPath: targetPath,
	}

	copySet := make(map[string]bool, len(lib.CopyResources))
	for _, c := range lib.CopyResources {
		copySet[strings.ToLower(strings.TrimSpace(c))] = true
	}
	badges := collectBadges(mf, meta)
	customWmDir := filepath.Join(o.dataDir, "watermarks")

	if lib.MoveMode == "strm" {
		if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
			return nil, fmt.Errorf("创建 STRM 输出目录失败: %w", err)
		}
		playURL := fsBackend.PlaybackURL(mf.Path)
		if err := os.WriteFile(targetPath, []byte(playURL+"\n"), 0o644); err != nil {
			return nil, fmt.Errorf("写入 STRM 文件失败: %w", err)
		}
		targetDir := filepath.Dir(targetPath)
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
		res.ResourcesCopied = o.exportLocalArtwork(targetDir, meta, copySet, badges, cfg.Watermark, customWmDir)
		mf.Status = "organized"
		if err := o.db.Model(&model.MediaFile{}).Where("id = ?", mf.ID).Update("status", mf.Status).Error; err != nil {
			return nil, fmt.Errorf("更新文件索引失败: %w", err)
		}
		return res, nil
	}

	// Remote move + remote NFO/artwork upload.
	if err := fsBackend.Move(ctx, mf.Path, targetPath); err != nil {
		return nil, fmt.Errorf("移动远程视频文件失败: %w", err)
	}

	remoteDir := remoteDirOf(targetPath)
	if lib.WriteNFO {
		nfoBytes, err := GenerateNFO(meta)
		if err != nil {
			return nil, fmt.Errorf("生成 NFO 失败: %w", err)
		}
		base := remoteBaseOf(targetPath)
		videoStem := strings.TrimSuffix(base, filepath.Ext(base))
		nfoPath := remoteJoin(remoteDir, videoStem+".nfo")
		if err := fsBackend.WriteFile(ctx, nfoPath, nfoBytes); err != nil {
			return nil, fmt.Errorf("上传 NFO 失败: %w", err)
		}
		res.NFOPath = nfoPath
	}

	uploadWatermarked := func(srcPath, dstRemote string) bool {
		tmpFile, err := os.CreateTemp("", "magpie-wm-*.jpg")
		if err != nil {
			return false
		}
		tmpPath := tmpFile.Name()
		_ = tmpFile.Close()
		defer os.Remove(tmpPath)

		if err := ApplyWatermarks(srcPath, tmpPath, badges, cfg.Watermark, customWmDir); err != nil {
			return false
		}
		data, err := os.ReadFile(tmpPath)
		if err != nil {
			return false
		}
		return fsBackend.WriteFile(ctx, dstRemote, data) == nil
	}

	uploadRaw := func(srcPath, dstRemote string) bool {
		data, err := os.ReadFile(srcPath)
		if err != nil {
			return false
		}
		return fsBackend.WriteFile(ctx, dstRemote, data) == nil
	}

	if copySet["poster"] {
		if src := o.resolveCachedDiskPath(meta.PosterURLs); src != "" {
			if uploadWatermarked(src, remoteJoin(remoteDir, "poster.jpg")) {
				res.ResourcesCopied++
			}
		}
	}
	if copySet["thumb"] {
		if src := o.resolveCachedDiskPath(meta.ThumbURLs); src != "" {
			if uploadWatermarked(src, remoteJoin(remoteDir, "thumb.jpg")) {
				res.ResourcesCopied++
			}
			if uploadRaw(src, remoteJoin(remoteDir, "fanart.jpg")) {
				res.ResourcesCopied++
			}
		}
	}
	if copySet["extrafanart"] {
		for _, stills := range meta.Extrafanart {
			idx := 1
			for _, u := range stills {
				if src := o.resolveCachedDiskPath([]string{u}); src != "" {
					dst := remoteJoin(remoteJoin(remoteDir, "extrafanart"), fmt.Sprintf("%d.jpg", idx))
					if uploadRaw(src, dst) {
						res.ResourcesCopied++
						idx++
					}
				}
			}
			break
		}
	}

	mf.Path = targetPath
	mf.PathKey = parsing.NormalizePathKey(targetPath)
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

func (o *Organizer) exportLocalArtwork(targetDir string, meta *model.Metadata, copySet map[string]bool, badges []string, wmCfg config.WatermarkConfig, customWmDir string) int {
	copied := 0
	if copySet["poster"] {
		if src := o.resolveCachedDiskPath(meta.PosterURLs); src != "" {
			if err := ApplyWatermarks(src, filepath.Join(targetDir, "poster.jpg"), badges, wmCfg, customWmDir); err == nil {
				copied++
			}
		}
	}
	if copySet["thumb"] {
		if src := o.resolveCachedDiskPath(meta.ThumbURLs); src != "" {
			if err := ApplyWatermarks(src, filepath.Join(targetDir, "thumb.jpg"), badges, wmCfg, customWmDir); err == nil {
				copied++
			}
			if err := copyRawFile(src, filepath.Join(targetDir, "fanart.jpg")); err == nil {
				copied++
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
						copied++
						idx++
					}
				}
			}
			break
		}
	}
	return copied
}

func remoteDirOf(p string) string {
	if strings.HasPrefix(p, `\\`) {
		idx := strings.LastIndex(p, `\`)
		if idx > 0 {
			return p[:idx]
		}
		return p
	}
	idx := strings.LastIndex(p, "/")
	if idx > 0 {
		return p[:idx]
	}
	return p
}

func remoteBaseOf(p string) string {
	if strings.HasPrefix(p, `\\`) {
		idx := strings.LastIndex(p, `\`)
		if idx >= 0 {
			return p[idx+1:]
		}
		return p
	}
	idx := strings.LastIndex(p, "/")
	if idx >= 0 {
		return p[idx+1:]
	}
	return p
}

func remoteJoin(dir, elem string) string {
	if strings.HasPrefix(dir, `\\`) {
		return strings.TrimRight(dir, `\`) + `\` + strings.TrimLeft(elem, `\`)
	}
	return strings.TrimRight(dir, "/") + "/" + strings.TrimLeft(elem, "/")
}
