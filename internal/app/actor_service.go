package app

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"gorm.io/gorm"

	"magpie/internal/core/resource"
	"magpie/internal/model"
)

type ActorItem struct {
	ID             uint     `json:"id"`
	Name           string   `json:"name"`
	Gender         string   `json:"gender"`
	Birthday       string   `json:"birthday"`
	Overview       string   `json:"overview"`
	Aliases        []string `json:"aliases"`
	FilmCount      int64    `json:"filmCount"`
	AvatarLocalURL string   `json:"avatarLocalUrl"`
}

type ActorDetail struct {
	Actor ActorItem      `json:"actor"`
	Films []MetadataItem `json:"films"`
}

type UpdateActorRequest struct {
	Name     string   `json:"name"`
	Gender   string   `json:"gender"`
	Birthday string   `json:"birthday"`
	Overview string   `json:"overview"`
	Aliases  []string `json:"aliases"`
}

type ActorService struct {
	db       *gorm.DB
	resStore *resource.Store
}

func NewActorService(db *gorm.DB, resStore *resource.Store) *ActorService {
	return &ActorService{db: db, resStore: resStore}
}

func (s *ActorService) List(keyword string) ([]ActorItem, error) {
	var actors []model.Actor
	if err := s.db.Order("name ASC").Find(&actors).Error; err != nil {
		return nil, err
	}

	var allAliases []model.ActorAlias
	_ = s.db.Find(&allAliases).Error
	aliasMap := make(map[uint][]string)
	for _, al := range allAliases {
		aliasMap[al.ActorID] = append(aliasMap[al.ActorID], al.Name)
	}

	// Count films and pick latest film cover as fallback portrait per actor name.
	var metas []model.Metadata
	_ = s.db.Select("id, actors, poster_urls, thumb_urls").Order("release_date DESC, id DESC").Find(&metas).Error
	filmCounts := make(map[string]int64)
	fallbackCovers := make(map[string][]string)
	for _, m := range metas {
		for _, aName := range m.Actors {
			filmCounts[aName]++
			if _, exists := fallbackCovers[aName]; !exists {
				cands := make([]string, 0, len(m.PosterURLs)+len(m.ThumbURLs))
				cands = append(cands, m.PosterURLs...)
				cands = append(cands, m.ThumbURLs...)
				if len(cands) > 0 {
					fallbackCovers[aName] = cands
				}
			}
		}
	}

	var allURLs []string
	for _, a := range actors {
		allURLs = append(allURLs, a.ImageURLs...)
		allURLs = append(allURLs, fallbackCovers[a.Name]...)
	}
	resLookup := s.resStore.LookupLocalURLs(allURLs)
	pickLocal := func(urls []string) string {
		for _, u := range urls {
			if local, ok := resLookup[u]; ok && local != "" {
				return local
			}
		}
		return ""
	}

	kw := strings.ToLower(strings.TrimSpace(keyword))
	items := make([]ActorItem, 0, len(actors))
	for _, a := range actors {
		aliases := aliasMap[a.ID]
		if aliases == nil {
			aliases = []string{}
		}
		if kw != "" {
			matched := strings.Contains(strings.ToLower(a.Name), kw)
			if !matched {
				for _, al := range aliases {
					if strings.Contains(strings.ToLower(al), kw) {
						matched = true
						break
					}
				}
			}
			if !matched {
				continue
			}
		}
		avatar := pickLocal(a.ImageURLs)
		if avatar == "" {
			avatar = pickLocal(fallbackCovers[a.Name])
		}
		items = append(items, ActorItem{
			ID:             a.ID,
			Name:           a.Name,
			Gender:         a.Gender,
			Birthday:       a.Birthday,
			Overview:       a.Overview,
			Aliases:        aliases,
			FilmCount:      filmCounts[a.Name],
			AvatarLocalURL: avatar,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].FilmCount != items[j].FilmCount {
			return items[i].FilmCount > items[j].FilmCount
		}
		return items[i].Name < items[j].Name
	})
	return items, nil
}

func (s *ActorService) GetByID(id uint) (*ActorDetail, error) {
	var a model.Actor
	if err := s.db.First(&a, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("未找到 ID=%d 的演员", id)
		}
		return nil, err
	}

	var aliasRows []model.ActorAlias
	_ = s.db.Where("actor_id = ?", a.ID).Find(&aliasRows).Error
	aliases := make([]string, 0, len(aliasRows))
	for _, r := range aliasRows {
		aliases = append(aliases, r.Name)
	}

	var allMetas []model.Metadata
	_ = s.db.Order("release_date DESC, id DESC").Find(&allMetas).Error
	var matchedMetas []model.Metadata
	urls := append([]string{}, a.ImageURLs...)
	for _, m := range allMetas {
		for _, name := range m.Actors {
			if name == a.Name {
				matchedMetas = append(matchedMetas, m)
				urls = append(urls, m.PosterURLs...)
				urls = append(urls, m.ThumbURLs...)
				break
			}
		}
	}

	resLookup := s.resStore.LookupLocalURLs(urls)
	films := make([]MetadataItem, 0, len(matchedMetas))
	for _, m := range matchedMetas {
		films = append(films, toMetadataItem(m, 0, resLookup, nil))
	}

	var avatar string
	for _, u := range a.ImageURLs {
		if local, ok := resLookup[u]; ok && local != "" {
			avatar = local
			break
		}
	}
	if avatar == "" && len(films) > 0 {
		avatar = films[0].PosterLocalURL
		if avatar == "" {
			avatar = films[0].ThumbLocalURL
		}
	}

	return &ActorDetail{
		Actor: ActorItem{
			ID:             a.ID,
			Name:           a.Name,
			Gender:         a.Gender,
			Birthday:       a.Birthday,
			Overview:       a.Overview,
			Aliases:        aliases,
			FilmCount:      int64(len(films)),
			AvatarLocalURL: avatar,
		},
		Films: films,
	}, nil
}

func (s *ActorService) Update(id uint, req UpdateActorRequest) (*ActorDetail, error) {
	var a model.Actor
	if err := s.db.First(&a, id).Error; err != nil {
		return nil, fmt.Errorf("未找到 ID=%d 的演员", id)
	}

	oldName := a.Name
	newName := strings.TrimSpace(req.Name)
	if newName == "" {
		newName = oldName
	}

	err := s.db.Transaction(func(tx *gorm.DB) error {
		a.Name = newName
		if g := strings.TrimSpace(req.Gender); g != "" {
			a.Gender = g
		}
		a.Birthday = strings.TrimSpace(req.Birthday)
		a.Overview = strings.TrimSpace(req.Overview)
		if err := tx.Save(&a).Error; err != nil {
			return err
		}

		// Replace aliases (excluding display name itself).
		if err := tx.Where("actor_id = ?", a.ID).Delete(&model.ActorAlias{}).Error; err != nil {
			return err
		}
		seen := map[string]struct{}{newName: {}}
		if oldName != newName {
			// Preserve old display name as an alias automatically.
			req.Aliases = append(req.Aliases, oldName)
		}
		for _, al := range req.Aliases {
			al = strings.TrimSpace(al)
			if al == "" {
				continue
			}
			if _, dup := seen[al]; dup {
				continue
			}
			seen[al] = struct{}{}
			if err := tx.Create(&model.ActorAlias{ActorID: a.ID, Name: al}).Error; err != nil {
				return err
			}
		}

		// Rewrite Metadata.Actors if display name changed.
		if oldName != newName {
			if err := rewriteMetadataActorName(tx, oldName, newName); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("更新演员失败: %w", err)
	}
	return s.GetByID(a.ID)
}

// Merge merges sourceID into targetID: moves source's name & aliases into target,
// rewrites all Metadata.Actors references from source.Name to target.Name, and deletes source.
func (s *ActorService) Merge(sourceID uint, targetID uint) (*ActorDetail, error) {
	if sourceID == targetID {
		return nil, fmt.Errorf("源演员和目标演员不能相同")
	}
	var src, dst model.Actor
	if err := s.db.First(&src, sourceID).Error; err != nil {
		return nil, fmt.Errorf("未找到源演员")
	}
	if err := s.db.First(&dst, targetID).Error; err != nil {
		return nil, fmt.Errorf("未找到目标演员")
	}

	err := s.db.Transaction(func(tx *gorm.DB) error {
		var srcAliases []model.ActorAlias
		_ = tx.Where("actor_id = ?", src.ID).Find(&srcAliases).Error
		var dstAliases []model.ActorAlias
		_ = tx.Where("actor_id = ?", dst.ID).Find(&dstAliases).Error

		existing := map[string]struct{}{dst.Name: {}}
		for _, al := range dstAliases {
			existing[al.Name] = struct{}{}
		}

		toAdd := []string{src.Name}
		for _, al := range srcAliases {
			toAdd = append(toAdd, al.Name)
		}
		for _, name := range toAdd {
			if _, dup := existing[name]; dup || name == "" {
				continue
			}
			existing[name] = struct{}{}
			if err := tx.Create(&model.ActorAlias{ActorID: dst.ID, Name: name}).Error; err != nil {
				return err
			}
		}

		// Fill blank profile fields on target from source.
		if (dst.Gender == "" || dst.Gender == "unknown") && src.Gender != "" && src.Gender != "unknown" {
			dst.Gender = src.Gender
		}
		if dst.Birthday == "" && src.Birthday != "" {
			dst.Birthday = src.Birthday
		}
		if dst.Overview == "" && src.Overview != "" {
			dst.Overview = src.Overview
		}
		if err := tx.Save(&dst).Error; err != nil {
			return err
		}

		if err := rewriteMetadataActorName(tx, src.Name, dst.Name); err != nil {
			return err
		}
		if err := tx.Where("actor_id = ?", src.ID).Delete(&model.ActorAlias{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.Actor{}, src.ID).Error
	})
	if err != nil {
		return nil, fmt.Errorf("合并演员失败: %w", err)
	}
	return s.GetByID(dst.ID)
}

func (s *ActorService) Delete(id uint) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("actor_id = ?", id).Delete(&model.ActorAlias{}).Error; err != nil {
			return err
		}
		res := tx.Delete(&model.Actor{}, id)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return fmt.Errorf("未找到 ID=%d 的演员", id)
		}
		return nil
	})
}

func rewriteMetadataActorName(tx *gorm.DB, fromName, toName string) error {
	var metas []model.Metadata
	if err := tx.Find(&metas).Error; err != nil {
		return err
	}
	for _, m := range metas {
		changed := false
		seen := make(map[string]struct{}, len(m.Actors))
		next := make([]string, 0, len(m.Actors))
		for _, a := range m.Actors {
			val := a
			if val == fromName {
				val = toName
				changed = true
			}
			if _, dup := seen[val]; dup {
				continue
			}
			seen[val] = struct{}{}
			next = append(next, val)
		}
		if changed {
			m.Actors = next
			if err := tx.Select("actors").Save(&m).Error; err != nil {
				return err
			}
		}
	}
	return nil
}
