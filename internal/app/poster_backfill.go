package app

import (
	"slices"

	"magpie/internal/core/applog"
	"magpie/internal/core/resource"
	"magpie/internal/model"
)

// BackfillCroppedPosters derives cropped posters from already cached covers for
// existing metadata whose local poster is missing or lower-res. Idempotent:
// derived assets are reused on subsequent runs. Returns number of updated rows.
func (s *MetadataService) BackfillCroppedPosters() int {
	if s.db == nil || s.resStore == nil {
		return 0
	}
	var rows []model.Metadata
	if err := s.db.Select("id", "number", "content_type", "poster_urls", "thumb_urls").Find(&rows).Error; err != nil {
		applog.Warn("scrape", "回填裁切海报查询失败: %v", err)
		return 0
	}

	updated := 0
	for _, row := range rows {
		derivedURL, err := s.resStore.CropPosterURLFromCache(&row)
		if err != nil || derivedURL == "" {
			continue
		}
		origPosters := append([]string(nil), row.PosterURLs...)
		resource.ApplyDerivedPoster(&row, derivedURL)
		if slices.Equal(origPosters, row.PosterURLs) {
			continue
		}
		if err := s.db.Model(&model.Metadata{}).Where("id = ?", row.ID).
			Select("poster_urls").Updates(&model.Metadata{PosterURLs: row.PosterURLs}).Error; err != nil {
			applog.Warn("scrape", "回填裁切海报写入失败 (%s): %v", row.Number, err)
			continue
		}
		updated++
	}
	if updated > 0 {
		applog.Info("scrape", "已为 %d 部影片从高清封面裁切竖版海报", updated)
	}
	return updated
}
