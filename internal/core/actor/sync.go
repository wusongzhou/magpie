package actor

import (
	"errors"
	"strings"

	"gorm.io/gorm"

	"magpie/internal/model"
)

// SyncFromNames resolves each name against Actor.Name and ActorAlias.Name,
// creating missing Actor entities and returning the canonical display names.
// genders optionally maps raw actor name to gender ("female"/"male") scraped
// from sites; it is applied when creating actors and used to backfill actors
// whose gender is still unknown.
func SyncFromNames(db *gorm.DB, names []string, genders map[string]string) ([]string, error) {
	if db == nil || len(names) == 0 {
		return names, nil
	}

	seen := make(map[string]struct{}, len(names))
	canonical := make([]string, 0, len(names))

	for _, raw := range names {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}

		resolved, err := resolveOrCreate(db, name, strings.TrimSpace(genders[name]))
		if err != nil {
			resolved = name
		}
		if _, dup := seen[resolved]; dup {
			continue
		}
		seen[resolved] = struct{}{}
		canonical = append(canonical, resolved)
	}
	return canonical, nil
}

func resolveOrCreate(db *gorm.DB, name string, gender string) (string, error) {
	var a model.Actor
	if err := db.Where("name = ?", name).First(&a).Error; err == nil {
		backfillGender(db, &a, gender)
		return a.Name, nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return name, err
	}

	var alias model.ActorAlias
	if err := db.Where("name = ?", name).First(&alias).Error; err == nil {
		if err := db.First(&a, alias.ActorID).Error; err == nil {
			backfillGender(db, &a, gender)
			return a.Name, nil
		}
	}

	created := model.Actor{
		Name:   name,
		Gender: "unknown",
	}
	if gender != "" && gender != "unknown" {
		created.Gender = gender
	}
	if err := db.Create(&created).Error; err != nil {
		return name, err
	}
	return created.Name, nil
}

// backfillGender fills the gender on an existing actor when it is still
// unknown and a gender was provided by the scraper. A manually set gender
// (anything other than unknown/empty) is never overwritten.
func backfillGender(db *gorm.DB, a *model.Actor, gender string) {
	if gender == "" || gender == "unknown" {
		return
	}
	if a.Gender != "" && a.Gender != "unknown" {
		return
	}
	if err := db.Model(a).Update("gender", gender).Error; err != nil {
		return
	}
	a.Gender = gender
}

// BackfillImages stores a scraped portrait URL on matching actors that do not yet have any image.
// Uses Select("image_urls").Save to properly invoke GORM's JSON serializer.
func BackfillImages(db *gorm.DB, images map[string]string) {
	if db == nil || len(images) == 0 {
		return
	}
	for rawName, imgURL := range images {
		name := strings.TrimSpace(rawName)
		imgURL = strings.TrimSpace(imgURL)
		if name == "" || imgURL == "" {
			continue
		}
		var a model.Actor
		if err := db.Where("name = ?", name).First(&a).Error; err != nil {
			var alias model.ActorAlias
			if aliasErr := db.Where("name = ?", name).First(&alias).Error; aliasErr != nil {
				continue
			}
			if err := db.First(&a, alias.ActorID).Error; err != nil {
				continue
			}
		}
		if len(a.ImageURLs) > 0 {
			continue
		}
		a.ImageURLs = []string{imgURL}
		_ = db.Select("image_urls").Save(&a).Error
	}
}
