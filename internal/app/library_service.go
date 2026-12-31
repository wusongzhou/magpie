package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"gorm.io/gorm"

	"magpie/internal/core/library"
	"magpie/internal/core/organize"
	"magpie/internal/core/parsing"
	"magpie/internal/core/task"
	"magpie/internal/model"
)

type LibraryItem struct {
	ID            uint     `json:"id"`
	Name          string   `json:"name"`
	RootPath      string   `json:"rootPath"`
	Automation    string   `json:"automation"`
	AutoOrganize  bool     `json:"autoOrganize"`
	MoveMode      string   `json:"moveMode"`
	VideoTemplate string   `json:"videoTemplate"`
	WriteNFO      bool     `json:"writeNfo"`
	CopyResources []string `json:"copyResources"`
	MinFileSize   int64    `json:"minFileSize"`
	FileCount     int64    `json:"fileCount"`
	CreatedAt     string   `json:"createdAt"`
	UpdatedAt     string   `json:"updatedAt"`
}

type CreateLibraryRequest struct {
	Name          string   `json:"name"`
	RootPath      string   `json:"rootPath"`
	Automation    string   `json:"automation"`
	AutoOrganize  bool     `json:"autoOrganize"`
	MoveMode      string   `json:"moveMode"`
	VideoTemplate string   `json:"videoTemplate"`
	WriteNFO      bool     `json:"writeNfo"`
	CopyResources []string `json:"copyResources"`
	MinFileSize   int64    `json:"minFileSize"`
}

type UpdateLibraryRequest struct {
	Name          string   `json:"name"`
	Automation    string   `json:"automation"`
	AutoOrganize  bool     `json:"autoOrganize"`
	MoveMode      string   `json:"moveMode"`
	VideoTemplate string   `json:"videoTemplate"`
	WriteNFO      bool     `json:"writeNfo"`
	CopyResources []string `json:"copyResources"`
	MinFileSize   int64    `json:"minFileSize"`
}

type MediaFileItem struct {
	ID              uint   `json:"id"`
	LibraryID       uint   `json:"libraryId"`
	LibraryName     string `json:"libraryName"`
	MetadataID      *uint  `json:"metadataId"`
	MetadataNumber  string `json:"metadataNumber"`
	Path            string `json:"path"`
	FileName        string `json:"fileName"`
	ExtractedNumber string `json:"extractedNumber"`
	FileSize        int64  `json:"fileSize"`
	Mosaic          string `json:"mosaic"`
	Definition      string `json:"definition"`
	HasSub          bool   `json:"hasSub"`
	Status          string `json:"status"`
	UpdatedAt       string `json:"updatedAt"`
}

type MediaFileListRequest struct {
	LibraryID uint   `json:"libraryId"`
	Status    string `json:"status"`
	Keyword   string `json:"keyword"`
	Page      int    `json:"page"`
	PageSize  int    `json:"pageSize"`
}

type MediaFileListResponse struct {
	Items []MediaFileItem `json:"items"`
	Total int64           `json:"total"`
	Page  int             `json:"page"`
}

type LibraryService struct {
	db        *gorm.DB
	taskMgr   *task.Manager
	watcher   *library.Watcher
	organizer *organize.Organizer
	pickDir   func() (string, error)
}

func NewLibraryService(db *gorm.DB, taskMgr *task.Manager, watcher *library.Watcher, organizer *organize.Organizer) *LibraryService {
	return &LibraryService{
		db:        db,
		taskMgr:   taskMgr,
		watcher:   watcher,
		organizer: organizer,
	}
}

func SetLibraryDirectoryPicker(s *LibraryService, fn func() (string, error)) {
	if s != nil {
		s.pickDir = fn
	}
}

func (s *LibraryService) PickDirectory() (string, error) {
	if s.pickDir == nil {
		return "", fmt.Errorf("目录选择器未初始化")
	}
	return s.pickDir()
}

func toLibraryItem(l model.Library, fileCount int64) LibraryItem {
	copyRes := l.CopyResources
	if copyRes == nil {
		copyRes = []string{}
	}
	return LibraryItem{
		ID:            l.ID,
		Name:          l.Name,
		RootPath:      l.RootPath,
		Automation:    l.Automation,
		AutoOrganize:  l.AutoOrganize,
		MoveMode:      l.MoveMode,
		VideoTemplate: l.VideoTemplate,
		WriteNFO:      l.WriteNFO,
		CopyResources: copyRes,
		MinFileSize:   l.MinFileSize,
		FileCount:     fileCount,
		CreatedAt:     l.CreatedAt.Format(time.RFC3339),
		UpdatedAt:     l.UpdatedAt.Format(time.RFC3339),
	}
}

func (s *LibraryService) syncWatcher() {
	if s.watcher != nil {
		_ = s.watcher.SyncLibraries()
	}
}

func (s *LibraryService) List() ([]LibraryItem, error) {
	var rows []model.Library
	if err := s.db.Order("id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}

	counts := make(map[uint]int64, len(rows))
	if len(rows) > 0 {
		type countRow struct {
			LibraryID uint
			Cnt       int64
		}
		var cntRows []countRow
		if err := s.db.Model(&model.MediaFile{}).
			Select("library_id, COUNT(*) AS cnt").
			Group("library_id").
			Scan(&cntRows).Error; err != nil {
			return nil, err
		}
		for _, cr := range cntRows {
			counts[cr.LibraryID] = cr.Cnt
		}
	}

	items := make([]LibraryItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, toLibraryItem(r, counts[r.ID]))
	}
	return items, nil
}

func (s *LibraryService) Create(req CreateLibraryRequest) (*LibraryItem, error) {
	rootPath := strings.TrimSpace(req.RootPath)
	if rootPath == "" {
		return nil, fmt.Errorf("媒体库目录不能为空")
	}
	cleanPath := filepath.Clean(rootPath)

	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = filepath.Base(cleanPath)
	}
	automation := strings.TrimSpace(req.Automation)
	if automation == "" {
		automation = "scrape"
	}
	moveMode := strings.TrimSpace(req.MoveMode)
	if moveMode == "" {
		moveMode = "move"
	}
	videoTemplate := strings.TrimSpace(req.VideoTemplate)
	if videoTemplate == "" {
		videoTemplate = "{studio}/{number}/{number}[-CD{cd?}][-{sub?}]"
	}
	copyRes := req.CopyResources
	if len(copyRes) == 0 {
		copyRes = []string{"poster", "thumb"}
	}

	lib := model.Library{
		Name:          name,
		RootPath:      cleanPath,
		Automation:    automation,
		AutoOrganize:  req.AutoOrganize,
		MoveMode:      moveMode,
		VideoTemplate: videoTemplate,
		WriteNFO:      req.WriteNFO,
		CopyResources: copyRes,
		MinFileSize:   req.MinFileSize,
		SubtitleExts:  parsing.DefaultSubtitleExts,
	}

	if err := s.db.Create(&lib).Error; err != nil {
		return nil, fmt.Errorf("创建媒体库失败: %w", err)
	}
	s.syncWatcher()
	item := toLibraryItem(lib, 0)
	return &item, nil
}

func (s *LibraryService) Update(id uint, req UpdateLibraryRequest) (*LibraryItem, error) {
	var lib model.Library
	if err := s.db.First(&lib, id).Error; err != nil {
		return nil, fmt.Errorf("未找到 ID=%d 的媒体库", id)
	}

	if name := strings.TrimSpace(req.Name); name != "" {
		lib.Name = name
	}
	if auto := strings.TrimSpace(req.Automation); auto != "" {
		lib.Automation = auto
	}
	lib.AutoOrganize = req.AutoOrganize
	if mm := strings.TrimSpace(req.MoveMode); mm != "" {
		lib.MoveMode = mm
	}
	if tpl := strings.TrimSpace(req.VideoTemplate); tpl != "" {
		lib.VideoTemplate = tpl
	}
	lib.WriteNFO = req.WriteNFO
	if req.CopyResources != nil {
		lib.CopyResources = req.CopyResources
	}
	lib.MinFileSize = req.MinFileSize

	if err := s.db.Save(&lib).Error; err != nil {
		return nil, fmt.Errorf("更新媒体库失败: %w", err)
	}
	s.syncWatcher()

	var cnt int64
	_ = s.db.Model(&model.MediaFile{}).Where("library_id = ?", lib.ID).Count(&cnt).Error
	item := toLibraryItem(lib, cnt)
	return &item, nil
}

// Delete removes a library and cascades deletion of its media_files index rows (disk files untouched).
func (s *LibraryService) Delete(id uint) error {
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("library_id = ?", id).Delete(&model.MediaFile{}).Error; err != nil {
			return err
		}
		res := tx.Delete(&model.Library{}, id)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return fmt.Errorf("未找到 ID=%d 的媒体库", id)
		}
		return nil
	})
	if err == nil {
		s.syncWatcher()
	}
	return err
}

func (s *LibraryService) ScanLibrary(id uint) (*TaskItem, error) {
	if s.taskMgr == nil {
		return nil, fmt.Errorf("任务管理器未初始化")
	}
	t, err := s.taskMgr.EnqueueScan(id)
	if err != nil {
		return nil, err
	}
	item := ToTaskItem(*t)
	return &item, nil
}

func (s *LibraryService) ListMediaFiles(req MediaFileListRequest) (MediaFileListResponse, error) {
	page := req.Page
	if page < 1 {
		page = 1
	}
	pageSize := req.PageSize
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 50
	}

	q := s.db.Model(&model.MediaFile{})
	if req.LibraryID > 0 {
		q = q.Where("library_id = ?", req.LibraryID)
	}
	switch strings.TrimSpace(req.Status) {
	case "pending":
		q = q.Where("metadata_id IS NULL")
	case "linked":
		q = q.Where("metadata_id IS NOT NULL AND status = ?", "linked")
	case "organized":
		q = q.Where("status = ?", "organized")
	}
	if kw := strings.TrimSpace(req.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("path LIKE ?", like)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return MediaFileListResponse{}, err
	}

	var rows []model.MediaFile
	if err := q.Order("updated_at DESC, id DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&rows).Error; err != nil {
		return MediaFileListResponse{}, err
	}

	var libs []model.Library
	_ = s.db.Find(&libs).Error
	libNames := make(map[uint]string, len(libs))
	for _, l := range libs {
		libNames[l.ID] = l.Name
	}

	var metaIDs []uint
	for _, r := range rows {
		if r.MetadataID != nil {
			metaIDs = append(metaIDs, *r.MetadataID)
		}
	}
	metaNums := make(map[uint]string, len(metaIDs))
	if len(metaIDs) > 0 {
		var metas []model.Metadata
		_ = s.db.Select("id, number").Where("id IN ?", metaIDs).Find(&metas).Error
		for _, m := range metas {
			metaNums[m.ID] = m.Number
		}
	}

	items := make([]MediaFileItem, 0, len(rows))
	for _, r := range rows {
		var metaNum string
		if r.MetadataID != nil {
			metaNum = metaNums[*r.MetadataID]
		}
		items = append(items, MediaFileItem{
			ID:              r.ID,
			LibraryID:       r.LibraryID,
			LibraryName:     libNames[r.LibraryID],
			MetadataID:      r.MetadataID,
			MetadataNumber:  metaNum,
			Path:            r.Path,
			FileName:        filepath.Base(r.Path),
			ExtractedNumber: parsing.ExtractNumberFromText(r.Path),
			FileSize:        r.FileSize,
			Mosaic:          r.Mosaic,
			Definition:      r.Definition,
			HasSub:          r.HasSubName || r.HasExtSub,
			Status:          r.Status,
			UpdatedAt:       r.UpdatedAt.Format(time.RFC3339),
		})
	}

	return MediaFileListResponse{
		Items: items,
		Total: total,
		Page:  page,
	}, nil
}

// BindMediaFile manually assigns a number to a disk video file.
// If matching Metadata already exists, binds immediately; otherwise optionally queues scraping.
func (s *LibraryService) BindMediaFile(fileID uint, number string, scrapeIfMissing bool) (*MediaFileItem, error) {
	normalized := parsing.ExtractNumberFromText(number)
	if normalized == "" {
		return nil, fmt.Errorf("请输入有效番号")
	}

	var mf model.MediaFile
	if err := s.db.First(&mf, fileID).Error; err != nil {
		return nil, fmt.Errorf("未找到 ID=%d 的本地文件", fileID)
	}

	var matches []model.Metadata
	if err := s.db.Where("number = ? COLLATE NOCASE", normalized).Order("id ASC").Find(&matches).Error; err != nil {
		return nil, err
	}

	var meta model.Metadata
	if len(matches) > 1 {
		return nil, fmt.Errorf("番号 %s 存在 %d 个条目，请在下方选择具体条目进行绑定", normalized, len(matches))
	} else if len(matches) == 1 {
		meta = matches[0]
		mf.MetadataID = &meta.ID
		mf.Status = "linked"
		if saveErr := s.db.Model(&mf).Updates(map[string]any{
			"metadata_id": mf.MetadataID,
			"status":      mf.Status,
		}).Error; saveErr != nil {
			return nil, saveErr
		}
	} else {
		if !scrapeIfMissing {
			return nil, fmt.Errorf("库中尚无番号 %s 的元数据（可勾选「不存在时立即刮削」）", normalized)
		}
		if s.taskMgr == nil {
			return nil, fmt.Errorf("任务管理器未初始化")
		}
		// Create stub first so file binds immediately, then enqueue scrape to enrich it!
		meta = model.Metadata{
			Number:      normalized,
			ContentType: parsing.GuessContentType(normalized),
			Title:       normalized,
		}
		if createErr := s.db.Create(&meta).Error; createErr != nil {
			return nil, createErr
		}
		mf.MetadataID = &meta.ID
		mf.Status = "linked"
		if saveErr := s.db.Model(&mf).Updates(map[string]any{
			"metadata_id": mf.MetadataID,
			"status":      mf.Status,
		}).Error; saveErr != nil {
			return nil, saveErr
		}
		_, _ = s.taskMgr.EnqueueScrapeForMetadata(meta.ID, normalized, nil, false)
	}

	var lib model.Library
	_ = s.db.First(&lib, mf.LibraryID).Error

	return &MediaFileItem{
		ID:              mf.ID,
		LibraryID:       mf.LibraryID,
		LibraryName:     lib.Name,
		MetadataID:      mf.MetadataID,
		MetadataNumber:  meta.Number,
		Path:            mf.Path,
		FileName:        filepath.Base(mf.Path),
		ExtractedNumber: parsing.ExtractNumberFromText(mf.Path),
		FileSize:        mf.FileSize,
		Mosaic:          mf.Mosaic,
		Definition:      mf.Definition,
		HasSub:          mf.HasSubName || mf.HasExtSub,
		Status:          mf.Status,
		UpdatedAt:       mf.UpdatedAt.Format(time.RFC3339),
	}, nil
}

// BindMediaFileToMetadata explicitly binds a local video file to a specific metadata ID
// (used when multiple metadata entries share the same number).
func (s *LibraryService) BindMediaFileToMetadata(fileID uint, metadataID uint) (*MediaFileItem, error) {
	var mf model.MediaFile
	if err := s.db.First(&mf, fileID).Error; err != nil {
		return nil, fmt.Errorf("未找到 ID=%d 的本地文件", fileID)
	}
	var meta model.Metadata
	if err := s.db.First(&meta, metadataID).Error; err != nil {
		return nil, fmt.Errorf("未找到 ID=%d 的元数据条目", metadataID)
	}
	mf.MetadataID = &meta.ID
	mf.Status = "linked"
	if err := s.db.Model(&mf).Updates(map[string]any{
		"metadata_id": mf.MetadataID,
		"status":      mf.Status,
	}).Error; err != nil {
		return nil, err
	}
	var lib model.Library
	_ = s.db.First(&lib, mf.LibraryID).Error
	return &MediaFileItem{
		ID:              mf.ID,
		LibraryID:       mf.LibraryID,
		LibraryName:     lib.Name,
		MetadataID:      mf.MetadataID,
		MetadataNumber:  meta.Number,
		Path:            mf.Path,
		FileName:        filepath.Base(mf.Path),
		ExtractedNumber: parsing.ExtractNumberFromText(mf.Path),
		FileSize:        mf.FileSize,
		Mosaic:          mf.Mosaic,
		Definition:      mf.Definition,
		HasSub:          mf.HasSubName || mf.HasExtSub,
		Status:          mf.Status,
		UpdatedAt:       mf.UpdatedAt.Format(time.RFC3339),
	}, nil
}

func (s *LibraryService) OrganizeFiles(fileIDs []uint) (*TaskItem, error) {
	if s.taskMgr == nil {
		return nil, fmt.Errorf("任务管理器未初始化")
	}
	t, err := s.taskMgr.EnqueueOrganize(fileIDs)
	if err != nil {
		return nil, err
	}
	item := ToTaskItem(*t)
	return &item, nil
}

func (s *LibraryService) PreviewOrganizePath(fileID uint) (string, error) {
	if s.organizer == nil {
		return "", fmt.Errorf("整理器未初始化")
	}
	var mf model.MediaFile
	if err := s.db.First(&mf, fileID).Error; err != nil {
		return "", fmt.Errorf("未找到 ID=%d 的本地文件", fileID)
	}
	if mf.MetadataID == nil {
		return "", fmt.Errorf("该文件尚未关联元数据")
	}
	var meta model.Metadata
	if err := s.db.First(&meta, *mf.MetadataID).Error; err != nil {
		return "", fmt.Errorf("关联的元数据不存在")
	}
	var lib model.Library
	if err := s.db.First(&lib, mf.LibraryID).Error; err != nil {
		return "", fmt.Errorf("所属媒体库不存在")
	}
	return s.organizer.PreviewPath(&mf, &meta, &lib)
}
