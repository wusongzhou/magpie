package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gorm.io/gorm"

	"magpie/internal/core/actor"
	"magpie/internal/core/parsing"
	"magpie/internal/model"
)

const (
	metadataExportFormat  = "magpie.metadata.export"
	metadataExportVersion = 1
	maxImportFileBytes    = 128 << 20
)

// MetadataExportResult reports the file written by ExportMetadata.
type MetadataExportResult struct {
	File  string `json:"file"`
	Count int    `json:"count"`
}

// MetadataImportResult reports how many entries ImportMetadata added or updated.
type MetadataImportResult struct {
	File    string `json:"file"`
	Total   int    `json:"total"`
	Added   int    `json:"added"`
	Updated int    `json:"updated"`
	Skipped int    `json:"skipped"`
}

type metadataExportEntry struct {
	Number        string                    `json:"number"`
	ContentType   string                    `json:"contentType"`
	Title         string                    `json:"title,omitempty"`
	OriginalTitle string                    `json:"originalTitle,omitempty"`
	ReleaseDate   string                    `json:"releaseDate,omitempty"`
	Runtime       int                       `json:"runtime,omitempty"`
	Plot          string                    `json:"plot,omitempty"`
	Studio        string                    `json:"studio,omitempty"`
	Publisher     string                    `json:"publisher,omitempty"`
	Series        string                    `json:"series,omitempty"`
	Director      string                    `json:"director,omitempty"`
	Actors        []string                  `json:"actors,omitempty"`
	ActorGenders  map[string]string         `json:"actorGenders,omitempty"`
	Tags          []string                  `json:"tags,omitempty"`
	PosterURLs    []string                  `json:"posterUrls,omitempty"`
	ThumbURLs     []string                  `json:"thumbUrls,omitempty"`
	Extrafanart   map[string][]string       `json:"extrafanart,omitempty"`
	Scores        map[string]float64        `json:"scores,omitempty"`
	FieldSources  map[string]string         `json:"fieldSources,omitempty"`
	LockedFields  []string                  `json:"lockedFields,omitempty"`
	Raw           map[string]map[string]any `json:"raw,omitempty"`
	UserTags      []string                  `json:"userTags,omitempty"`
	CreatedAt     string                    `json:"createdAt,omitempty"`
	UpdatedAt     string                    `json:"updatedAt,omitempty"`
}

type metadataExportPayload struct {
	Format     string                `json:"format"`
	Version    int                   `json:"version"`
	ExportedAt string                `json:"exportedAt"`
	Entries    []metadataExportEntry `json:"entries"`
}

// SetMetadataTransferDialogs wires the native save/open dialogs used by
// ExportMetadata and ImportMetadata.
func SetMetadataTransferDialogs(s *MetadataService, save, open func() (string, error)) {
	if s == nil {
		return
	}
	s.pickExportPath = save
	s.pickImportPath = open
}

// ExportMetadata asks for a destination file and writes every metadata entry as JSON.
func (s *MetadataService) ExportMetadata() (*MetadataExportResult, error) {
	if s.pickExportPath == nil {
		return nil, errors.New("导出路径选择器未初始化")
	}
	path, err := s.pickExportPath()
	if err != nil {
		return nil, err
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, nil
	}
	if filepath.Ext(path) == "" {
		path += ".json"
	}
	return s.exportMetadataToFile(path)
}

func (s *MetadataService) exportMetadataToFile(path string) (*MetadataExportResult, error) {
	var rows []model.Metadata
	if err := s.db.Order("id ASC").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("读取元数据失败: %w", err)
	}

	ids := make([]uint, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	userTags := s.loadUserTagsForIDs(ids)

	entries := make([]metadataExportEntry, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, metadataExportEntry{
			Number:        row.Number,
			ContentType:   row.ContentType,
			Title:         row.Title,
			OriginalTitle: row.OriginalTitle,
			ReleaseDate:   row.ReleaseDate,
			Runtime:       row.Runtime,
			Plot:          row.Plot,
			Studio:        row.Studio,
			Publisher:     row.Publisher,
			Series:        row.Series,
			Director:      row.Director,
			Actors:        cloneStrings(row.Actors),
			ActorGenders:  cloneStringMap(row.ActorGenders),
			Tags:          cloneStrings(row.Tags),
			PosterURLs:    filterTransferURLs(row.PosterURLs),
			ThumbURLs:     filterTransferURLs(row.ThumbURLs),
			Extrafanart:   cloneStringSliceMap(row.Extrafanart),
			Scores:        cloneFloatMap(row.Scores),
			FieldSources:  cloneStringMap(row.FieldSources),
			LockedFields:  cloneStrings(row.LockedFields),
			Raw:           cloneRawMap(row.Raw),
			UserTags:      userTags[row.ID],
			CreatedAt:     row.CreatedAt.Format(time.RFC3339),
			UpdatedAt:     row.UpdatedAt.Format(time.RFC3339),
		})
	}

	payload := metadataExportPayload{
		Format:     metadataExportFormat,
		Version:    metadataExportVersion,
		ExportedAt: time.Now().Format(time.RFC3339),
		Entries:    entries,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("序列化元数据失败: %w", err)
	}
	data = append(data, '\n')
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return nil, fmt.Errorf("写入导出临时文件失败: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return nil, fmt.Errorf("保存导出文件失败: %w", err)
	}
	return &MetadataExportResult{File: path, Count: len(entries)}, nil
}

// ImportMetadata asks for an exported JSON file and merges its entries into the library.
func (s *MetadataService) ImportMetadata() (*MetadataImportResult, error) {
	if s.pickImportPath == nil {
		return nil, errors.New("导入路径选择器未初始化")
	}
	path, err := s.pickImportPath()
	if err != nil {
		return nil, err
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, nil
	}
	return s.importMetadataFromFile(path)
}

func (s *MetadataService) importMetadataFromFile(path string) (*MetadataImportResult, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("无法读取导入文件: %w", err)
	}
	if info.Size() > maxImportFileBytes {
		return nil, fmt.Errorf("导入文件过大（上限 %d MB）", maxImportFileBytes>>20)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取导入文件失败: %w", err)
	}

	var payload metadataExportPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, fmt.Errorf("解析导入文件失败: %w", err)
	}
	if payload.Format != "" && payload.Format != metadataExportFormat {
		return nil, fmt.Errorf("不是 Magpie 导出的元数据文件")
	}
	if payload.Version != metadataExportVersion {
		return nil, fmt.Errorf("不支持的导出文件版本: %d", payload.Version)
	}

	added, updated, skipped, err := s.importMetadataEntries(payload.Entries)
	if err != nil {
		return nil, err
	}
	return &MetadataImportResult{
		File:    path,
		Total:   len(payload.Entries),
		Added:   added,
		Updated: updated,
		Skipped: skipped,
	}, nil
}

func metadataMatchBase(number, contentType string) string {
	return parsing.FoldNumber(number) + "\x00" + strings.ToLower(strings.TrimSpace(contentType))
}

func metadataExactKey(number, contentType, studio string) string {
	return metadataMatchBase(number, contentType) + "\x00" + strings.ToLower(strings.TrimSpace(studio))
}

func (s *MetadataService) importMetadataEntries(entries []metadataExportEntry) (added, updated, skipped int, err error) {
	var existing []model.Metadata
	if err := s.db.Order("id ASC").Find(&existing).Error; err != nil {
		return 0, 0, 0, fmt.Errorf("读取已有元数据失败: %w", err)
	}
	exactIndex := make(map[string]int, len(existing))
	fallbackIndex := make(map[string][]int, len(existing))
	for i := range existing {
		base := metadataMatchBase(existing[i].Number, existing[i].ContentType)
		exactIndex[metadataExactKey(existing[i].Number, existing[i].ContentType, existing[i].Studio)] = i
		fallbackIndex[base] = append(fallbackIndex[base], i)
	}

	err = s.db.Transaction(func(tx *gorm.DB) error {
		for _, entry := range entries {
			number := strings.TrimSpace(entry.Number)
			if number == "" {
				skipped++
				continue
			}
			contentType := strings.ToLower(strings.TrimSpace(entry.ContentType))
			if contentType == "" {
				contentType = parsing.GuessContentType(number)
			}
			studio := strings.TrimSpace(entry.Studio)
			base := metadataMatchBase(number, contentType)
			exact := metadataExactKey(number, contentType, studio)

			idx, found := exactIndex[exact]
			if !found {
				candidates := fallbackIndex[base]
				if len(candidates) == 1 {
					candIdx := candidates[0]
					candStudio := strings.TrimSpace(existing[candIdx].Studio)
					// Only fall back when at least one side lacks a studio;
					// two distinct non-empty studios sharing a number are separate variants.
					if candStudio == "" || studio == "" {
						idx = candIdx
						found = true
					}
				}
			}

			if found {
				rec := existing[idx]
				oldExact := metadataExactKey(rec.Number, rec.ContentType, rec.Studio)
				applyMetadataExportEntry(&rec, entry, number, contentType, studio)
				if err := syncImportedActors(tx, &rec); err != nil {
					return fmt.Errorf("同步 %s 演员失败: %w", number, err)
				}
				if err := tx.Save(&rec).Error; err != nil {
					return fmt.Errorf("更新 %s 失败: %w", number, err)
				}
				if err := s.replaceImportedUserTags(tx, rec.ID, entry.UserTags); err != nil {
					return fmt.Errorf("更新 %s 用户标签失败: %w", number, err)
				}
				existing[idx] = rec
				if oldExact != exact {
					delete(exactIndex, oldExact)
				}
				exactIndex[exact] = idx
				updated++
				continue
			}

			rec := model.Metadata{}
			applyMetadataExportEntry(&rec, entry, number, contentType, studio)
			now := time.Now()
			rec.CreatedAt = parseExportTime(entry.CreatedAt, now)
			rec.UpdatedAt = parseExportTime(entry.UpdatedAt, now)
			if err := syncImportedActors(tx, &rec); err != nil {
				return fmt.Errorf("同步 %s 演员失败: %w", number, err)
			}
			if err := tx.Create(&rec).Error; err != nil {
				return fmt.Errorf("导入 %s 失败: %w", number, err)
			}
			if err := s.replaceImportedUserTags(tx, rec.ID, entry.UserTags); err != nil {
				return fmt.Errorf("写入 %s 用户标签失败: %w", number, err)
			}
			existing = append(existing, rec)
			idx = len(existing) - 1
			exactIndex[exact] = idx
			fallbackIndex[base] = append(fallbackIndex[base], idx)
			added++
		}
		return nil
	})
	if err != nil {
		return 0, 0, 0, err
	}
	return added, updated, skipped, nil
}

func applyMetadataExportEntry(rec *model.Metadata, entry metadataExportEntry, number, contentType, studio string) {
	rec.Number = number
	rec.ContentType = contentType
	rec.Title = strings.TrimSpace(entry.Title)
	if rec.Title == "" {
		rec.Title = number
	}
	rec.OriginalTitle = strings.TrimSpace(entry.OriginalTitle)
	rec.ReleaseDate = strings.TrimSpace(entry.ReleaseDate)
	rec.Runtime = entry.Runtime
	rec.Plot = entry.Plot
	rec.Studio = studio
	rec.Publisher = entry.Publisher
	rec.Series = entry.Series
	rec.Director = entry.Director
	rec.Actors = cloneStrings(entry.Actors)
	rec.ActorGenders = cloneStringMap(entry.ActorGenders)
	rec.Tags = cloneStrings(entry.Tags)
	rec.PosterURLs = filterTransferURLs(entry.PosterURLs)
	rec.ThumbURLs = filterTransferURLs(entry.ThumbURLs)
	rec.Extrafanart = cloneStringSliceMap(entry.Extrafanart)
	rec.Scores = cloneFloatMap(entry.Scores)
	rec.FieldSources = cloneStringMap(entry.FieldSources)
	rec.LockedFields = cloneStrings(entry.LockedFields)
	rec.Raw = cloneRawMap(entry.Raw)
}

func filterTransferURLs(in []string) []string {
	if len(in) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(in))
	for _, raw := range in {
		u := strings.TrimSpace(raw)
		if u == "" || strings.HasPrefix(u, "derived://") {
			continue
		}
		out = append(out, u)
	}
	return out
}

func syncImportedActors(tx *gorm.DB, rec *model.Metadata) error {
	if len(rec.Actors) == 0 {
		return nil
	}
	synced, err := actor.SyncFromNames(tx, rec.Actors, rec.ActorGenders)
	if err != nil {
		return err
	}
	rec.Actors = synced
	return nil
}

func (s *MetadataService) replaceImportedUserTags(tx *gorm.DB, metadataID uint, tags []string) error {
	if err := tx.Where("metadata_id = ?", metadataID).Delete(&model.MetadataUserTag{}).Error; err != nil {
		return err
	}
	seen := make(map[string]struct{}, len(tags))
	for _, raw := range tags {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		ut, err := s.getOrCreateUserTag(tx, name)
		if err != nil {
			return err
		}
		if err := tx.Create(&model.MetadataUserTag{MetadataID: metadataID, UserTagID: ut.ID}).Error; err != nil {
			return err
		}
	}
	return nil
}

func parseExportTime(value string, fallback time.Time) time.Time {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return fallback
	}
	return parsed
}

func cloneStrings(in []string) []string {
	if len(in) == 0 {
		return []string{}
	}
	out := make([]string, len(in))
	copy(out, in)
	return out
}

func cloneStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return map[string]string{}
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func cloneFloatMap(in map[string]float64) map[string]float64 {
	if len(in) == 0 {
		return map[string]float64{}
	}
	out := make(map[string]float64, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func cloneStringSliceMap(in map[string][]string) map[string][]string {
	if len(in) == 0 {
		return map[string][]string{}
	}
	out := make(map[string][]string, len(in))
	for k, v := range in {
		out[k] = cloneStrings(v)
	}
	return out
}

func cloneRawMap(in map[string]map[string]any) map[string]map[string]any {
	if len(in) == 0 {
		return map[string]map[string]any{}
	}
	out := make(map[string]map[string]any, len(in))
	for k, v := range in {
		if v == nil {
			out[k] = map[string]any{}
			continue
		}
		inner := make(map[string]any, len(v))
		for ik, iv := range v {
			inner[ik] = iv
		}
		out[k] = inner
	}
	return out
}
