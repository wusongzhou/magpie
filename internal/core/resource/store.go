package resource

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"gorm.io/gorm"

	"magpie/internal/core/scraper"
	"magpie/internal/model"
)

const RoutePrefix = "/resources/"

// Store manages locally cached/derived media files under {dataDir}/resources.
type Store struct {
	baseDir string
	db      *gorm.DB

	mu       sync.Mutex
	urlLocks map[string]*sync.Mutex
}

func NewStore(dataDir string, db *gorm.DB) (*Store, error) {
	baseDir := filepath.Join(dataDir, "resources")
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return nil, fmt.Errorf("create resources dir: %w", err)
	}
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, fmt.Errorf("resolve resources dir: %w", err)
	}
	return &Store{
		baseDir:  absBase,
		db:       db,
		urlLocks: make(map[string]*sync.Mutex),
	}, nil
}

func (s *Store) BaseDir() string {
	return s.baseDir
}

func (s *Store) lockForURL(rawURL string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.urlLocks[rawURL]
	if !ok {
		m = &sync.Mutex{}
		s.urlLocks[rawURL] = m
	}
	return m
}

// ResolveSafePath resolves a relative path inside the resources directory,
// rejecting any path traversal outside baseDir.
func (s *Store) ResolveSafePath(relPath string) (string, error) {
	trimmed := strings.TrimSpace(relPath)
	if trimmed == "" || strings.ContainsRune(trimmed, 0) {
		return "", fmt.Errorf("invalid resource path")
	}

	slashPath := strings.ReplaceAll(trimmed, "\\", "/")
	for _, seg := range strings.Split(slashPath, "/") {
		if seg == ".." {
			return "", fmt.Errorf("path traversal rejected")
		}
	}

	cleaned := filepath.Clean(filepath.FromSlash(strings.TrimPrefix(slashPath, "/")))
	if cleaned == "." || filepath.IsAbs(cleaned) {
		return "", fmt.Errorf("invalid resource path")
	}

	fullPath := filepath.Join(s.baseDir, cleaned)
	absPath, err := filepath.Abs(fullPath)
	if err != nil {
		return "", fmt.Errorf("resolve resource path: %w", err)
	}

	rel, err := filepath.Rel(s.baseDir, absPath)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path escapes resource root")
	}
	return absPath, nil
}

func inferExtension(rawURL string, mimeType string) string {
	switch mimeType {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	}
	if u, err := url.Parse(rawURL); err == nil {
		if ext := strings.ToLower(filepath.Ext(u.Path)); len(ext) >= 2 && len(ext) <= 6 {
			return ext
		}
	}
	if exts, err := mime.ExtensionsByType(mimeType); err == nil && len(exts) > 0 {
		return exts[0]
	}
	return ".bin"
}

// Download fetches rawURL into {baseDir}/{sha256[:2]}/{sha256}{ext} and persists
// a model.Resource record. Cached resources whose local file still exists are reused.
func (s *Store) Download(ctx context.Context, client scraper.HTTPClient, rawURL string, referer string) (*model.Resource, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil, fmt.Errorf("empty resource URL")
	}

	urlMu := s.lockForURL(rawURL)
	urlMu.Lock()
	defer urlMu.Unlock()

	if s.db != nil {
		var existing model.Resource
		err := s.db.Where("url = ?", rawURL).First(&existing).Error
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

	headers := map[string]string{
		"Accept": "image/avif,image/webp,image/apng,image/*,*/*;q=0.8",
	}
	if strings.TrimSpace(referer) != "" {
		headers["Referer"] = referer
	}

	resp, err := client.Get(ctx, rawURL, headers, nil)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: HTTP %d", rawURL, resp.StatusCode)
	}
	if len(resp.Body) == 0 {
		return nil, fmt.Errorf("download %s: empty body", rawURL)
	}

	mimeType := http.DetectContentType(resp.Body)
	sum := sha256.Sum256(resp.Body)
	hashHex := hex.EncodeToString(sum[:])
	ext := inferExtension(rawURL, mimeType)

	relPath := filepath.ToSlash(filepath.Join(hashHex[:2], hashHex+ext))
	absPath, err := s.ResolveSafePath(relPath)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
		return nil, fmt.Errorf("create resource subdir: %w", err)
	}
	if err := os.WriteFile(absPath, resp.Body, 0o644); err != nil {
		return nil, fmt.Errorf("write resource file: %w", err)
	}

	res := model.Resource{
		URL:       rawURL,
		LocalPath: relPath,
		MimeType:  mimeType,
		Size:      int64(len(resp.Body)),
		SHA256:    hashHex,
		Meta:      map[string]any{},
	}

	if s.db != nil {
		var existing model.Resource
		err := s.db.Where("url = ?", rawURL).First(&existing).Error
		if err == nil {
			res.ID = existing.ID
			if err := s.db.Model(&existing).Updates(map[string]any{
				"local_path": res.LocalPath,
				"mime_type":  res.MimeType,
				"size":       res.Size,
				"sha256":     res.SHA256,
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

// LookupLocalURLs maps external URLs to served "/resources/{localPath}" paths for cached files.
func (s *Store) LookupLocalURLs(urls []string) map[string]string {
	out := map[string]string{}
	if s == nil || s.db == nil || len(urls) == 0 {
		return out
	}

	uniq := make([]string, 0, len(urls))
	seen := make(map[string]struct{}, len(urls))
	for _, u := range urls {
		u = strings.TrimSpace(u)
		if u == "" {
			continue
		}
		if _, dup := seen[u]; dup {
			continue
		}
		seen[u] = struct{}{}
		uniq = append(uniq, u)
	}
	if len(uniq) == 0 {
		return out
	}

	var rows []model.Resource
	if err := s.db.Where("url IN ?", uniq).Find(&rows).Error; err != nil {
		return out
	}
	for _, r := range rows {
		if r.LocalPath != "" {
			out[r.URL] = RoutePrefix + filepath.ToSlash(r.LocalPath)
		}
	}
	return out
}

// FirstLocalURL returns the first locally cached "/resources/..." URL from candidates.
func FirstLocalURL(urls []string, lookup map[string]string) string {
	for _, u := range urls {
		if local, ok := lookup[u]; ok && local != "" {
			return local
		}
	}
	return ""
}

type CleanupResult struct {
	RemovedCount   int   `json:"removedCount"`
	ReclaimedBytes int64 `json:"reclaimedBytes"`
}

// CleanupUnused removes Resource rows and disk files no longer referenced by any Metadata or Actor.
func (s *Store) CleanupUnused() (CleanupResult, error) {
	var res CleanupResult
	if s == nil || s.db == nil {
		return res, nil
	}

	referenced := make(map[string]struct{})

	var metas []model.Metadata
	if err := s.db.Select("poster_urls, thumb_urls, extrafanart").Find(&metas).Error; err != nil {
		return res, err
	}
	for _, m := range metas {
		for _, u := range m.PosterURLs {
			referenced[u] = struct{}{}
		}
		for _, u := range m.ThumbURLs {
			referenced[u] = struct{}{}
		}
		for _, stills := range m.Extrafanart {
			for _, u := range stills {
				referenced[u] = struct{}{}
			}
		}
	}

	var actors []model.Actor
	if err := s.db.Select("image_urls").Find(&actors).Error; err != nil {
		return res, err
	}
	for _, a := range actors {
		for _, u := range a.ImageURLs {
			referenced[u] = struct{}{}
		}
	}

	var allResources []model.Resource
	if err := s.db.Find(&allResources).Error; err != nil {
		return res, err
	}

	for _, r := range allResources {
		if _, inUse := referenced[r.URL]; inUse {
			continue
		}
		if r.LocalPath != "" {
			if abs, err := s.ResolveSafePath(r.LocalPath); err == nil {
				if info, sErr := os.Stat(abs); sErr == nil {
					res.ReclaimedBytes += info.Size()
				}
				_ = os.Remove(abs)
			}
		}
		if err := s.db.Delete(&model.Resource{}, r.ID).Error; err == nil {
			res.RemovedCount++
		}
	}
	return res, nil
}

// NewAssetHandler wraps a Wails AssetHandler so requests under /resources/
// serve local files directly from Store.BaseDir while all other paths delegate to next.
func NewAssetHandler(next http.Handler, store *Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, RoutePrefix) {
			next.ServeHTTP(w, r)
			return
		}

		relPath := strings.TrimPrefix(r.URL.Path, RoutePrefix)
		safePath, err := store.ResolveSafePath(relPath)
		if err != nil {
			http.Error(w, "Invalid resource path", http.StatusBadRequest)
			return
		}

		f, err := os.Open(safePath)
		if err != nil {
			if os.IsNotExist(err) {
				http.Error(w, "Resource not found", http.StatusNotFound)
				return
			}
			http.Error(w, "Failed to open resource", http.StatusInternalServerError)
			return
		}
		defer f.Close()

		info, err := f.Stat()
		if err != nil || info.IsDir() {
			http.Error(w, "Resource not found", http.StatusNotFound)
			return
		}

		http.ServeContent(w, r, info.Name(), info.ModTime(), f)
	})
}
