package actor

import (
	"errors"
	"strings"

	"gorm.io/gorm"

	"magpie/internal/model"
)

// SyncFromNames resolves each name against Actor.Name and ActorAlias.Name,
// creating missing Actor entities and returning the canonical display names.
func SyncFromNames(db *gorm.DB, names []string) ([]string, error) {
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

		resolvedName, err := resolveOrCreate(db, name)
		if err != nil {
			resolvedName = name
		}
		if _, dup := seen[resolvedName]; dup {
			continue
		}
		seen[resolvedName] = struct{}{}
		canonical = append(canonical, resolvedName)
	}
	return canonical, nil
}

func resolveOrCreate(db *gorm.DB, name string) (string, error) {
	var a model.Actor
	if err := db.Where("name = ?", name).First(&a).Error; err == nil {
		return a.Name, nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return name, err
	}

	var alias model.ActorAlias
	if err := db.Where("name = ?", name).First(&alias).Error; err == nil {
		if err := db.First(&a, alias.ActorID).Error; err == nil {
			return a.Name, nil
		}
	}

	created := model.Actor{
		Name:   name,
		Gender: "unknown",
	}
	if err := db.Create(&created).Error; err != nil {
		return name, err
	}
	return created.Name, nil
}
