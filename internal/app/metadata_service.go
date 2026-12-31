package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"

	"magpie/internal/core/actor"
	"magpie/internal/core/aggregate"
	"magpie/internal/core/parsing"
	"magpie/internal/core/resource"
	"magpie/internal/core/scraper"
	"magpie/internal/model"
)

const FavoriteTagName = "收藏"

type MetadataListRequest struct {
	Keyword      string `json:"keyword"`
	ContentType  string `json:"contentType"`
	Actor        string `json:"actor"`
	UserTag      string `json:"userTag"`
	OnlyFavorite bool   `json:"onlyFavorite"`
	SortBy       string `json:"sortBy"`
	Page         int    `json:"page"`
	PageSize     int    `json:"pageSize"`
}

type UserTagStat struct {
	Name  string `json:"name"`
	Count int64  `json:"count"`
}

type MetadataItem struct {
	ID             uint              `json:"id"`
	Number         string            `json:"number"`
	ContentType    string            `json:"contentType"`
	Title          string            `json:"title"`
	OriginalTitle  string            `json:"originalTitle"`
	ReleaseDate    string            `json:"releaseDate"`
	Runtime        int               `json:"runtime"`
	Plot           string            `json:"plot"`
	Studio         string            `json:"studio"`
	Publisher      string            `json:"publisher"`
	Series         string            `json:"series"`
	Director       string            `json:"director"`
	Actors         []string          `json:"actors"`
	Tags           []string          `json:"tags"`
	UserTags       []string          `json:"userTags"`
	IsFavorite     bool              `json:"isFavorite"`
	PosterURLs     []string          `json:"posterUrls"`
	ThumbURLs      []string          `json:"thumbUrls"`
	PosterLocalURL string            `json:"posterLocalUrl"`
	ThumbLocalURL  string            `json:"thumbLocalUrl"`
	FieldSources   map[string]string `json:"fieldSources"`
	LockedFields   []string          `json:"lockedFields"`
	MediaFileCount int64             `json:"mediaFileCount"`
	CreatedAt      string            `json:"createdAt"`
	UpdatedAt      string            `json:"updatedAt"`
}

type RawSourceSnapshot struct {
	Site          string   `json:"site"`
	Title         string   `json:"title"`
	OriginalTitle string   `json:"originalTitle"`
	ReleaseDate   string   `json:"releaseDate"`
	Runtime       int      `json:"runtime"`
	Plot          string   `json:"plot"`
	Studio        string   `json:"studio"`
	Publisher     string   `json:"publisher"`
	Series        string   `json:"series"`
	Director      string   `json:"director"`
	Actors        []string `json:"actors"`
	Tags          []string `json:"tags"`
	PosterURLs    []string `json:"posterUrls"`
	ThumbURLs     []string `json:"thumbUrls"`
	Score         *float64 `json:"score"`
	SourceURL     string   `json:"sourceUrl"`
}

type LinkedMediaFile struct {
	ID         uint   `json:"id"`
	LibraryID  uint   `json:"libraryId"`
	Path       string `json:"path"`
	FileSize   int64  `json:"fileSize"`
	Mosaic     string `json:"mosaic"`
	Definition string `json:"definition"`
	HasSub     bool   `json:"hasSub"`
}

type MetadataDetail struct {
	Item             MetadataItem        `json:"item"`
	Scores           map[string]float64  `json:"scores"`
	Extrafanart      map[string][]string `json:"extrafanart"`
	ExtrafanartLocal map[string][]string `json:"extrafanartLocal"`
	Sources          []RawSourceSnapshot `json:"sources"`
	MediaFiles       []LinkedMediaFile   `json:"mediaFiles"`
}

type UpdateMetadataRequest struct {
	ContentType   *string   `json:"contentType"`
	Title         *string   `json:"title"`
	OriginalTitle *string   `json:"originalTitle"`
	ReleaseDate   *string   `json:"releaseDate"`
	Runtime       *int      `json:"runtime"`
	Plot          *string   `json:"plot"`
	Studio        *string   `json:"studio"`
	Publisher     *string   `json:"publisher"`
	Series        *string   `json:"series"`
	Director      *string   `json:"director"`
	Actors        *[]string `json:"actors"`
	Tags          *[]string `json:"tags"`
}

type MetadataListResponse struct {
	Items []MetadataItem `json:"items"`
	Total int64          `json:"total"`
	Page  int            `json:"page"`
}

type MetadataService struct {
	db             *gorm.DB
	resStore       *resource.Store
	pickExportPath func() (string, error)
	pickImportPath func() (string, error)
}

func NewMetadataService(db *gorm.DB, resStore *resource.Store) *MetadataService {
	return &MetadataService{
		db:       db,
		resStore: resStore,
	}
}

func toMetadataItem(m model.Metadata, fileCount int64, resLookup map[string]string, userTags []string) MetadataItem {
	actors := m.Actors
	if actors == nil {
		actors = []string{}
	}
	tags := m.Tags
	if tags == nil {
		tags = []string{}
	}
	if userTags == nil {
		userTags = []string{}
	}
	isFav := false
	for _, ut := range userTags {
		if ut == FavoriteTagName {
			isFav = true
			break
		}
	}
	posters := m.PosterURLs
	if posters == nil {
		posters = []string{}
	}
	thumbs := m.ThumbURLs
	if thumbs == nil {
		thumbs = []string{}
	}
	sources := m.FieldSources
	if sources == nil {
		sources = map[string]string{}
	}
	locked := m.LockedFields
	if locked == nil {
		locked = []string{}
	}
	return MetadataItem{
		ID:             m.ID,
		Number:         m.Number,
		ContentType:    m.ContentType,
		Title:          m.Title,
		OriginalTitle:  m.OriginalTitle,
		ReleaseDate:    m.ReleaseDate,
		Runtime:        m.Runtime,
		Plot:           m.Plot,
		Studio:         m.Studio,
		Publisher:      m.Publisher,
		Series:         m.Series,
		Director:       m.Director,
		Actors:         actors,
		Tags:           tags,
		UserTags:       userTags,
		IsFavorite:     isFav,
		PosterURLs:     posters,
		ThumbURLs:      thumbs,
		PosterLocalURL: resource.FirstLocalURL(posters, resLookup),
		ThumbLocalURL:  resource.FirstLocalURL(thumbs, resLookup),
		FieldSources:   sources,
		LockedFields:   locked,
		MediaFileCount: fileCount,
		CreatedAt:      m.CreatedAt.Format(time.RFC3339),
		UpdatedAt:      m.UpdatedAt.Format(time.RFC3339),
	}
}

func (s *MetadataService) loadUserTagsForIDs(ids []uint) map[uint][]string {
	out := make(map[uint][]string, len(ids))
	if len(ids) == 0 {
		return out
	}
	type row struct {
		MetadataID uint
		Name       string
	}
	var rows []row
	_ = s.db.Table("metadata_user_tags").
		Select("metadata_user_tags.metadata_id, user_tags.name").
		Joins("JOIN user_tags ON user_tags.id = metadata_user_tags.user_tag_id").
		Where("metadata_user_tags.metadata_id IN ?", ids).
		Order("user_tags.name ASC").
		Scan(&rows).Error
	for _, r := range rows {
		out[r.MetadataID] = append(out[r.MetadataID], r.Name)
	}
	return out
}

func (s *MetadataService) List(req MetadataListRequest) (MetadataListResponse, error) {
	page := req.Page
	if page < 1 {
		page = 1
	}
	pageSize := req.PageSize
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 24
	}

	q := s.db.Model(&model.Metadata{})
	if kw := strings.TrimSpace(req.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("number LIKE ? OR title LIKE ? OR studio LIKE ?", like, like, like)
	}
	if ct := strings.TrimSpace(req.ContentType); ct != "" {
		q = q.Where("content_type = ?", ct)
	}
	if actor := strings.TrimSpace(req.Actor); actor != "" {
		if quoted, err := json.Marshal(actor); err == nil {
			escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(string(quoted))
			q = q.Where(`actors LIKE ? ESCAPE '\'`, "%"+escaped+"%")
		}
	}

	filterTag := strings.TrimSpace(req.UserTag)
	if req.OnlyFavorite {
		filterTag = FavoriteTagName
	}
	if filterTag != "" {
		q = q.Where(
			"id IN (SELECT mut.metadata_id FROM metadata_user_tags mut JOIN user_tags ut ON ut.id = mut.user_tag_id WHERE ut.name = ?)",
			filterTag,
		)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return MetadataListResponse{}, err
	}

	orderClause := "created_at DESC, id DESC"
	switch strings.TrimSpace(req.SortBy) {
	case "release_desc":
		orderClause = "release_date DESC, id DESC"
	case "number_asc":
		orderClause = "number ASC, id ASC"
	}

	var rows []model.Metadata
	if err := q.Order(orderClause).
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&rows).Error; err != nil {
		return MetadataListResponse{}, err
	}

	items, err := s.hydrateMetadataItems(rows)
	if err != nil {
		return MetadataListResponse{}, err
	}

	return MetadataListResponse{
		Items: items,
		Total: total,
		Page:  page,
	}, nil
}

func (s *MetadataService) hydrateMetadataItems(rows []model.Metadata) ([]MetadataItem, error) {
	counts := make(map[uint]int64, len(rows))
	var allURLs []string
	ids := make([]uint, 0, len(rows))
	if len(rows) > 0 {
		for _, r := range rows {
			ids = append(ids, r.ID)
			allURLs = append(allURLs, r.PosterURLs...)
			allURLs = append(allURLs, r.ThumbURLs...)
		}
		type countRow struct {
			MetadataID uint
			Cnt        int64
		}
		var cntRows []countRow
		if err := s.db.Model(&model.MediaFile{}).
			Select("metadata_id, COUNT(*) AS cnt").
			Where("metadata_id IN ?", ids).
			Group("metadata_id").
			Scan(&cntRows).Error; err != nil {
			return nil, err
		}
		for _, cr := range cntRows {
			counts[cr.MetadataID] = cr.Cnt
		}
	}

	resLookup := s.resStore.LookupLocalURLs(allURLs)
	userTagsMap := s.loadUserTagsForIDs(ids)

	items := make([]MetadataItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, toMetadataItem(r, counts[r.ID], resLookup, userTagsMap[r.ID]))
	}
	return items, nil
}

func (s *MetadataService) GetByID(id uint) (*MetadataDetail, error) {
	var row model.Metadata
	if err := s.db.First(&row, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("未找到 ID=%d 的元数据条目", id)
		}
		return nil, err
	}
	var mfRows []model.MediaFile
	if err := s.db.Where("metadata_id = ?", row.ID).Order("path ASC").Find(&mfRows).Error; err != nil {
		return nil, err
	}
	fileCount := int64(len(mfRows))
	linkedFiles := make([]LinkedMediaFile, 0, len(mfRows))
	for _, mf := range mfRows {
		linkedFiles = append(linkedFiles, LinkedMediaFile{
			ID:         mf.ID,
			LibraryID:  mf.LibraryID,
			Path:       mf.Path,
			FileSize:   mf.FileSize,
			Mosaic:     mf.Mosaic,
			Definition: mf.Definition,
			HasSub:     mf.HasSubName || mf.HasExtSub,
		})
	}

	var urls []string
	urls = append(urls, row.PosterURLs...)
	urls = append(urls, row.ThumbURLs...)
	for _, stills := range row.Extrafanart {
		urls = append(urls, stills...)
	}
	resLookup := s.resStore.LookupLocalURLs(urls)
	userTagsMap := s.loadUserTagsForIDs([]uint{row.ID})

	extrafanart := row.Extrafanart
	if extrafanart == nil {
		extrafanart = map[string][]string{}
	}
	extrafanartLocal := make(map[string][]string, len(extrafanart))
	for site, stills := range extrafanart {
		localList := make([]string, 0, len(stills))
		for _, u := range stills {
			if l, ok := resLookup[u]; ok {
				localList = append(localList, l)
			}
		}
		if len(localList) > 0 {
			extrafanartLocal[site] = localList
		}
	}

	scores := row.Scores
	if scores == nil {
		scores = map[string]float64{}
	}

	var siteNames []string
	for k := range row.Raw {
		siteNames = append(siteNames, k)
	}
	sort.Strings(siteNames)

	sources := make([]RawSourceSnapshot, 0, len(siteNames))
	for _, site := range siteNames {
		rm, err := scraper.RawMetadataFromMap(site, row.Raw[site])
		if err != nil || rm == nil {
			continue
		}
		actorNames := make([]string, 0, len(rm.Actors))
		for _, a := range rm.Actors {
			if strings.TrimSpace(a.Name) != "" {
				actorNames = append(actorNames, a.Name)
			}
		}
		tags := rm.Tags
		if tags == nil {
			tags = []string{}
		}
		posters := rm.PosterURLs
		if posters == nil {
			posters = []string{}
		}
		thumbs := rm.ThumbURLs
		if thumbs == nil {
			thumbs = []string{}
		}
		sources = append(sources, RawSourceSnapshot{
			Site:          site,
			Title:         rm.Title,
			OriginalTitle: rm.OriginalTitle,
			ReleaseDate:   rm.ReleaseDate,
			Runtime:       rm.Runtime,
			Plot:          rm.Plot,
			Studio:        rm.Studio,
			Publisher:     rm.Publisher,
			Series:        rm.Series,
			Director:      rm.Director,
			Actors:        actorNames,
			Tags:          tags,
			PosterURLs:    posters,
			ThumbURLs:     thumbs,
			Score:         rm.Score,
			SourceURL:     rm.SourceURL,
		})
	}

	return &MetadataDetail{
		Item:             toMetadataItem(row, fileCount, resLookup, userTagsMap[row.ID]),
		Scores:           scores,
		Extrafanart:      extrafanart,
		ExtrafanartLocal: extrafanartLocal,
		Sources:          sources,
		MediaFiles:       linkedFiles,
	}, nil
}

// CreateStub creates a minimal metadata record keyed by number (case-insensitive unique).
func (s *MetadataService) CreateStub(number string) (*MetadataItem, error) {
	trimmed := parsing.ExtractNumberFromText(number)
	if trimmed == "" {
		return nil, fmt.Errorf("番号不能为空")
	}

	var existing model.Metadata
	err := s.db.Where("number = ? COLLATE NOCASE", trimmed).First(&existing).Error
	if err == nil {
		return nil, fmt.Errorf("番号 %q 已存在", existing.Number)
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	row := model.Metadata{
		Number:      trimmed,
		ContentType: parsing.GuessContentType(trimmed),
		Title:       trimmed,
	}
	if err := s.db.Create(&row).Error; err != nil {
		return nil, fmt.Errorf("创建元数据失败: %w", err)
	}

	item := toMetadataItem(row, 0, nil, nil)
	return &item, nil
}

// CreateVariant explicitly creates an additional metadata entry for a number that may already exist
// (for handling studio collisions or censored vs uncensored editions of the same number).
func (s *MetadataService) CreateVariant(number string, contentType string, studio string) (*MetadataItem, error) {
	trimmed := parsing.ExtractNumberFromText(number)
	if trimmed == "" {
		return nil, fmt.Errorf("番号不能为空")
	}
	ct := strings.ToLower(strings.TrimSpace(contentType))
	if ct == "" {
		ct = parsing.GuessContentType(trimmed)
	}
	row := model.Metadata{
		Number:      trimmed,
		ContentType: ct,
		Title:       trimmed,
		Studio:      strings.TrimSpace(studio),
	}
	if row.Studio != "" {
		row.FieldSources = map[string]string{aggregate.FieldStudio: "manual"}
		row.LockedFields = []string{aggregate.FieldStudio}
	}
	if err := s.db.Create(&row).Error; err != nil {
		return nil, fmt.Errorf("创建同号条目失败: %w", err)
	}
	item := toMetadataItem(row, 0, nil, nil)
	return &item, nil
}

// ListByNumber returns all metadata entries sharing the same case-insensitive number.
func (s *MetadataService) ListByNumber(number string) ([]MetadataItem, error) {
	trimmed := strings.TrimSpace(number)
	if trimmed == "" {
		return []MetadataItem{}, nil
	}
	var rows []model.Metadata
	if err := s.db.Where("number = ? COLLATE NOCASE", trimmed).Order("id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return s.hydrateMetadataItems(rows)
}

func (s *MetadataService) getOrCreateUserTag(tx *gorm.DB, name string) (model.UserTag, error) {
	var ut model.UserTag
	err := tx.Where("name = ?", name).First(&ut).Error
	if err == nil {
		return ut, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return ut, err
	}
	ut = model.UserTag{Name: name}
	if err := tx.Create(&ut).Error; err != nil {
		return ut, err
	}
	return ut, nil
}

func (s *MetadataService) ToggleFavorite(id uint) (bool, error) {
	var isNowFav bool
	err := s.db.Transaction(func(tx *gorm.DB) error {
		ut, err := s.getOrCreateUserTag(tx, FavoriteTagName)
		if err != nil {
			return err
		}
		var link model.MetadataUserTag
		findErr := tx.Where("metadata_id = ? AND user_tag_id = ?", id, ut.ID).First(&link).Error
		if findErr == nil {
			if err := tx.Delete(&link).Error; err != nil {
				return err
			}
			isNowFav = false
			return nil
		}
		if !errors.Is(findErr, gorm.ErrRecordNotFound) {
			return findErr
		}
		if err := tx.Create(&model.MetadataUserTag{MetadataID: id, UserTagID: ut.ID}).Error; err != nil {
			return err
		}
		isNowFav = true
		return nil
	})
	return isNowFav, err
}

func (s *MetadataService) SetUserTags(id uint, tags []string) (*MetadataDetail, error) {
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("metadata_id = ?", id).Delete(&model.MetadataUserTag{}).Error; err != nil {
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
			if err := tx.Create(&model.MetadataUserTag{MetadataID: id, UserTagID: ut.ID}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetByID(id)
}

func (s *MetadataService) ListUserTags() ([]UserTagStat, error) {
	var rows []UserTagStat
	err := s.db.Table("user_tags").
		Select("user_tags.name, COUNT(metadata_user_tags.metadata_id) AS count").
		Joins("JOIN metadata_user_tags ON metadata_user_tags.user_tag_id = user_tags.id").
		Group("user_tags.id, user_tags.name").
		Order("count DESC, user_tags.name ASC").
		Scan(&rows).Error
	if rows == nil {
		rows = []UserTagStat{}
	}
	return rows, err
}

func mergeLockedFields(existing []string, add []string) []string {
	seen := make(map[string]struct{}, len(existing)+len(add))
	out := make([]string, 0, len(existing)+len(add))
	for _, f := range existing {
		if _, dup := seen[f]; !dup && f != "" {
			seen[f] = struct{}{}
			out = append(out, f)
		}
	}
	for _, f := range add {
		if _, dup := seen[f]; !dup && f != "" {
			seen[f] = struct{}{}
			out = append(out, f)
		}
	}
	return out
}

// UpdateFields performs a manual partial update (WriteModeManual):
// only non-nil fields are updated, and those fields are automatically added to LockedFields.
func (s *MetadataService) UpdateFields(id uint, req UpdateMetadataRequest) (*MetadataDetail, error) {
	var row model.Metadata
	if err := s.db.First(&row, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("未找到 ID=%d 的元数据条目", id)
		}
		return nil, err
	}

	if row.FieldSources == nil {
		row.FieldSources = map[string]string{}
	}
	var touched []string

	if req.ContentType != nil && strings.TrimSpace(*req.ContentType) != "" {
		row.ContentType = strings.ToLower(strings.TrimSpace(*req.ContentType))
	}
	if req.Title != nil {
		row.Title = strings.TrimSpace(*req.Title)
		row.FieldSources[aggregate.FieldTitle] = "manual"
		touched = append(touched, aggregate.FieldTitle)
	}
	if req.OriginalTitle != nil {
		row.OriginalTitle = strings.TrimSpace(*req.OriginalTitle)
		row.FieldSources[aggregate.FieldOriginalTitle] = "manual"
		touched = append(touched, aggregate.FieldOriginalTitle)
	}
	if req.ReleaseDate != nil {
		row.ReleaseDate = strings.TrimSpace(*req.ReleaseDate)
		row.FieldSources[aggregate.FieldReleaseDate] = "manual"
		touched = append(touched, aggregate.FieldReleaseDate)
	}
	if req.Runtime != nil {
		row.Runtime = *req.Runtime
		row.FieldSources[aggregate.FieldRuntime] = "manual"
		touched = append(touched, aggregate.FieldRuntime)
	}
	if req.Plot != nil {
		row.Plot = strings.TrimSpace(*req.Plot)
		row.FieldSources[aggregate.FieldPlot] = "manual"
		touched = append(touched, aggregate.FieldPlot)
	}
	if req.Studio != nil {
		row.Studio = strings.TrimSpace(*req.Studio)
		row.FieldSources[aggregate.FieldStudio] = "manual"
		touched = append(touched, aggregate.FieldStudio)
	}
	if req.Publisher != nil {
		row.Publisher = strings.TrimSpace(*req.Publisher)
		row.FieldSources[aggregate.FieldPublisher] = "manual"
		touched = append(touched, aggregate.FieldPublisher)
	}
	if req.Series != nil {
		row.Series = strings.TrimSpace(*req.Series)
		row.FieldSources[aggregate.FieldSeries] = "manual"
		touched = append(touched, aggregate.FieldSeries)
	}
	if req.Director != nil {
		row.Director = strings.TrimSpace(*req.Director)
		row.FieldSources[aggregate.FieldDirector] = "manual"
		touched = append(touched, aggregate.FieldDirector)
	}
	if req.Actors != nil {
		synced, err := actor.SyncFromNames(s.db, *req.Actors, row.ActorGenders)
		if err == nil {
			row.Actors = synced
		} else {
			row.Actors = *req.Actors
		}
		row.FieldSources[aggregate.FieldActors] = "manual"
		touched = append(touched, aggregate.FieldActors)
	}
	if req.Tags != nil {
		row.Tags = *req.Tags
		row.FieldSources[aggregate.FieldTags] = "manual"
		touched = append(touched, aggregate.FieldTags)
	}

	if len(touched) > 0 {
		row.LockedFields = mergeLockedFields(row.LockedFields, touched)
		if err := s.db.Save(&row).Error; err != nil {
			return nil, fmt.Errorf("更新元数据失败: %w", err)
		}
	}

	return s.GetByID(row.ID)
}

// SetLockedFields replaces the field lock set on a metadata entry.
func (s *MetadataService) SetLockedFields(id uint, lockedFields []string) (*MetadataDetail, error) {
	var row model.Metadata
	if err := s.db.First(&row, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("未找到 ID=%d 的元数据条目", id)
		}
		return nil, err
	}
	allowed := make(map[string]struct{}, len(aggregate.AllLockableFields))
	for _, f := range aggregate.AllLockableFields {
		allowed[f] = struct{}{}
	}
	clean := make([]string, 0, len(lockedFields))
	seen := make(map[string]struct{}, len(lockedFields))
	for _, f := range lockedFields {
		if _, ok := allowed[f]; !ok {
			continue
		}
		if _, dup := seen[f]; dup {
			continue
		}
		seen[f] = struct{}{}
		clean = append(clean, f)
	}
	row.LockedFields = clean
	if err := s.db.Model(&row).UpdateColumn("locked_fields", row.LockedFields).Error; err != nil {
		return nil, fmt.Errorf("更新字段锁失败: %w", err)
	}
	return s.GetByID(row.ID)
}

// Delete removes a metadata entry and nullifies linked media_files (preserving disk indexes).
func (s *MetadataService) Delete(id uint) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.MediaFile{}).
			Where("metadata_id = ?", id).
			Updates(map[string]any{"metadata_id": nil, "status": "pending"}).Error; err != nil {
			return err
		}
		if err := tx.Where("metadata_id = ?", id).Delete(&model.MetadataUserTag{}).Error; err != nil {
			return err
		}
		res := tx.Delete(&model.Metadata{}, id)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return fmt.Errorf("未找到 ID=%d 的元数据条目", id)
		}
		return nil
	})
}
