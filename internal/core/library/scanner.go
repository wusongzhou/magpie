package library

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gorm.io/gorm"

	"magpie/internal/core/parsing"
	"magpie/internal/core/storage"
	"magpie/internal/model"
)

type ScanResult struct {
	Added        int `json:"added"`
	Updated      int `json:"updated"`
	Linked       int `json:"linked"`
	QueuedScrape int `json:"queuedScrape"`
	Skipped      int `json:"skipped"`
	Removed      int `json:"removed"`
}

type ScrapeEnqueuer func(number string, sites []string, forceRefetch bool) (*model.Task, error)
type OrganizeEnqueuer func(fileIDs []uint) (*model.Task, error)
type EventEmitter func(eventName string, payload any)

type Scanner struct {
	db              *gorm.DB
	enqueueScrape   ScrapeEnqueuer
	enqueueOrganize OrganizeEnqueuer
	emit            EventEmitter
}

func NewScanner(db *gorm.DB, enqueueScrape ScrapeEnqueuer, enqueueOrganize OrganizeEnqueuer, emit EventEmitter) *Scanner {
	return &Scanner{
		db:              db,
		enqueueScrape:   enqueueScrape,
		enqueueOrganize: enqueueOrganize,
		emit:            emit,
	}
}

func (s *Scanner) SetCallbacks(enqueueScrape ScrapeEnqueuer, enqueueOrganize OrganizeEnqueuer, emit EventEmitter) {
	s.enqueueScrape = enqueueScrape
	s.enqueueOrganize = enqueueOrganize
	s.emit = emit
}

func shouldSkipDir(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasPrefix(lower, ".") || lower == "extrafanart" || lower == ".amane_trash" || lower == ".magpie_trash"
}

func matchesAnyRegex(name string, patterns []string) bool {
	for _, p := range patterns {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		re, err := regexp.Compile(p)
		if err != nil {
			continue
		}
		if re.MatchString(name) {
			return true
		}
	}
	return false
}

// RegisterOrUpdateFile indexes a single disk video file into media_files,
// auto-linking it to existing Metadata by number or queueing scrape/organize per library settings.
func (s *Scanner) RegisterOrUpdateFile(lib model.Library, filePath string, fileSize int64) (added bool, linked bool, queuedScrape bool, mf *model.MediaFile, err error) {
	if !parsing.IsVideoFile(filePath) {
		return false, false, false, nil, nil
	}
	if lib.MinFileSize > 0 && fileSize < lib.MinFileSize {
		return false, false, false, nil, nil
	}

	baseName := filepath.Base(filePath)
	if lib.TrailerPattern != "" && matchesAnyRegex(baseName, []string{lib.TrailerPattern}) {
		return false, false, false, nil, nil
	}
	if matchesAnyRegex(baseName, lib.BlacklistPatterns) {
		return false, false, false, nil, nil
	}

	var absPath string
	if storage.IsRemote(lib) {
		absPath = strings.TrimSpace(filePath)
	} else {
		var absErr error
		absPath, absErr = filepath.Abs(filePath)
		if absErr != nil {
			absPath = filepath.Clean(filePath)
		}
	}
	pathKey := parsing.NormalizePathKey(absPath)
	fi := parsing.ParseFileInfo(absPath, lib.SubtitleExts)

	var existing model.MediaFile
	findErr := s.db.Where("path = ?", absPath).First(&existing).Error
	if findErr != nil && !errors.Is(findErr, gorm.ErrRecordNotFound) {
		return false, false, false, nil, findErr
	}

	isNew := errors.Is(findErr, gorm.ErrRecordNotFound)
	if isNew {
		existing = model.MediaFile{
			LibraryID:  lib.ID,
			Path:       absPath,
			PathKey:    pathKey,
			FileSize:   fileSize,
			Mosaic:     fi.Mosaic,
			Definition: fi.Definition,
			HasSubName: fi.HasSubName,
			HasExtSub:  fi.HasExtSub,
			Status:     "pending",
		}
		if err := s.db.Create(&existing).Error; err != nil {
			return false, false, false, nil, err
		}
		added = true
	} else {
		existing.FileSize = fileSize
		existing.PathKey = pathKey
		existing.Mosaic = fi.Mosaic
		existing.Definition = fi.Definition
		existing.HasSubName = fi.HasSubName
		existing.HasExtSub = fi.HasExtSub
		if err := s.db.Save(&existing).Error; err != nil {
			return false, false, false, nil, err
		}
	}

	// Auto-link to existing Metadata by case-insensitive number with collision disambiguation.
	if existing.MetadataID == nil && fi.Number != "" {
		var candidates []model.Metadata
		if err := s.db.Where("number = ? COLLATE NOCASE", fi.Number).Find(&candidates).Error; err == nil {
			if len(candidates) == 0 {
				if lib.Automation == "scrape" && s.enqueueScrape != nil {
					if _, qErr := s.enqueueScrape(fi.Number, nil, false); qErr == nil {
						queuedScrape = true
					}
				}
			} else if picked := pickUniqueMetadataForFile(candidates, absPath, fi.Mosaic); picked != nil {
				existing.MetadataID = &picked.ID
				existing.Status = "linked"
				if err := s.db.Model(&existing).Updates(map[string]any{
					"metadata_id": existing.MetadataID,
					"status":      existing.Status,
				}).Error; err != nil {
					return added, false, false, &existing, err
				}
				linked = true
				if lib.AutoOrganize && s.enqueueOrganize != nil {
					_, _ = s.enqueueOrganize([]uint{existing.ID})
				}
			}
			// If multiple candidates remain ambiguous, leave unlinked for manual selection.
		}
	}

	return added, linked, queuedScrape, &existing, nil
}

// ScanLibrary walks a library root (local, WebDAV, or SMB), registers/updates video files,
// auto-links matching Metadata, and prunes stale MediaFile rows whose files disappeared.
func (s *Scanner) ScanLibrary(ctx context.Context, lib model.Library) (ScanResult, error) {
	var res ScanResult
	fsBackend, err := storage.OpenForLibrary(lib)
	if err != nil {
		return res, err
	}
	defer fsBackend.Close()

	isRemote := storage.IsRemote(lib)
	seenPaths := make(map[string]struct{})
	queuedNumbers := make(map[string]struct{})

	walkErr := fsBackend.Walk(ctx, shouldSkipDir, func(entry storage.FileEntry) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if entry.IsDir || !parsing.IsVideoFile(entry.AbsPath) {
			return nil
		}

		seenPaths[parsing.NormalizePathKey(entry.AbsPath)] = struct{}{}

		// Avoid queueing duplicate scrape tasks for the same number within one scan.
		origEnq := s.enqueueScrape
		dedupScanner := *s
		dedupScanner.enqueueScrape = func(number string, sites []string, forceRefetch bool) (*model.Task, error) {
			fold := parsing.FoldNumber(number)
			if _, dup := queuedNumbers[fold]; dup {
				return nil, errors.New("already queued")
			}
			if origEnq == nil {
				return nil, errors.New("no enqueuer")
			}
			t, qErr := origEnq(number, sites, forceRefetch)
			if qErr == nil {
				queuedNumbers[fold] = struct{}{}
			}
			return t, qErr
		}

		added, linked, queued, mf, regErr := dedupScanner.RegisterOrUpdateFile(lib, entry.AbsPath, entry.Size)
		if regErr != nil {
			res.Skipped++
			return nil
		}
		if mf == nil {
			res.Skipped++
			return nil
		}
		if added {
			res.Added++
		} else {
			res.Updated++
		}
		if linked {
			res.Linked++
		}
		if queued {
			res.QueuedScrape++
		}
		return nil
	})
	if walkErr != nil {
		return res, walkErr
	}

	// Prune stale DB indexes in this library that no longer exist.
	var existingFiles []model.MediaFile
	if err := s.db.Where("library_id = ?", lib.ID).Find(&existingFiles).Error; err == nil {
		for _, ef := range existingFiles {
			if _, ok := seenPaths[ef.PathKey]; !ok {
				shouldDelete := isRemote
				if !isRemote {
					if _, statErr := os.Stat(ef.Path); os.IsNotExist(statErr) {
						shouldDelete = true
					}
				}
				if shouldDelete {
					if delErr := s.db.Delete(&model.MediaFile{}, ef.ID).Error; delErr == nil {
						res.Removed++
					}
				}
			}
		}
	}

	if s.emit != nil {
		s.emit("library:updated", lib.Name)
	}
	return res, nil
}

// AutoLinkByMetadata binds any unlinked MediaFile whose extracted number matches meta.Number.
// Returns count of newly linked files and IDs of files whose libraries have AutoOrganize enabled.
func (s *Scanner) AutoLinkByMetadata(meta *model.Metadata) (int, []uint, error) {
	if meta == nil || strings.TrimSpace(meta.Number) == "" {
		return 0, nil, nil
	}
	targetFold := parsing.FoldNumber(meta.Number)
	if targetFold == "" {
		return 0, nil, nil
	}

	var unlinked []model.MediaFile
	if err := s.db.Where("metadata_id IS NULL").Find(&unlinked).Error; err != nil {
		return 0, nil, err
	}
	if len(unlinked) == 0 {
		return 0, nil, nil
	}

	var libs []model.Library
	_ = s.db.Find(&libs).Error
	autoOrgLibs := make(map[uint]bool, len(libs))
	for _, l := range libs {
		autoOrgLibs[l.ID] = l.AutoOrganize
	}

	var sameNumber []model.Metadata
	_ = s.db.Where("number = ? COLLATE NOCASE", meta.Number).Find(&sameNumber).Error

	linkedCount := 0
	var toOrganize []uint
	for _, mf := range unlinked {
		extracted := parsing.ExtractNumberFromText(mf.Path)
		if extracted == "" || parsing.FoldNumber(extracted) != targetFold {
			continue
		}
		if len(sameNumber) > 1 {
			picked := pickUniqueMetadataForFile(sameNumber, mf.Path, mf.Mosaic)
			if picked == nil || picked.ID != meta.ID {
				continue
			}
		}
		if err := s.db.Model(&model.MediaFile{}).Where("id = ?", mf.ID).Updates(map[string]any{
			"metadata_id": meta.ID,
			"status":      "linked",
		}).Error; err != nil {
			continue
		}
		linkedCount++
		if autoOrgLibs[mf.LibraryID] {
			toOrganize = append(toOrganize, mf.ID)
		}
	}

	if linkedCount > 0 && s.emit != nil {
		s.emit("library:updated", meta.Number)
	}
	return linkedCount, toOrganize, nil
}

// pickUniqueMetadataForFile disambiguates multiple Metadata rows sharing the same number
// using file mosaic markers (uncensored/censored) and studio name presence in the file path.
// Returns nil if candidates remain ambiguous so we never auto-link a file to the wrong movie.
func pickUniqueMetadataForFile(candidates []model.Metadata, filePath string, mosaic string) *model.Metadata {
	if len(candidates) == 0 {
		return nil
	}
	if len(candidates) == 1 {
		c := candidates[0]
		return &c
	}

	pool := candidates
	// 1. Disambiguate by studio name appearing in file path (case-insensitive).
	lowerPath := strings.ToLower(filePath)
	var byStudio []model.Metadata
	for _, c := range pool {
		st := strings.TrimSpace(c.Studio)
		if st != "" && strings.Contains(lowerPath, strings.ToLower(st)) {
			byStudio = append(byStudio, c)
		}
	}
	if len(byStudio) == 1 {
		return &byStudio[0]
	}
	if len(byStudio) > 1 {
		pool = byStudio
	}

	// 2. Disambiguate by mosaic tag vs contentType.
	m := strings.ToLower(strings.TrimSpace(mosaic))
	if m == "uncensored" || m == "censored" {
		var byType []model.Metadata
		for _, c := range pool {
			if strings.EqualFold(c.ContentType, m) {
				byType = append(byType, c)
			}
		}
		if len(byType) == 1 {
			return &byType[0]
		}
	}

	return nil
}
