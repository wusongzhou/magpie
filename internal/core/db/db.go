package db

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"magpie/internal/model"
)

// Open initializes a pure-Go SQLite database with WAL mode, busy_timeout,
// foreign keys, single-writer connection pooling, and runs AutoMigrate.
func Open(dbPath string) (*gorm.DB, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, fmt.Errorf("create db directory: %w", err)
	}

	dsn := fmt.Sprintf(
		"%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)",
		filepath.ToSlash(dbPath),
	)

	gormDB, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		return nil, fmt.Errorf("open sqlite db: %w", err)
	}

	sqlDB, err := gormDB.DB()
	if err != nil {
		return nil, fmt.Errorf("get underlying sql.DB: %w", err)
	}
	// Prevent SQLite write lock contention under concurrent goroutines.
	sqlDB.SetMaxOpenConns(1)

	if err := gormDB.AutoMigrate(
		&model.Metadata{},
		&model.MediaFile{},
		&model.Library{},
		&model.Resource{},
		&model.Task{},
		&model.Actor{},
		&model.ActorAlias{},
		&model.UserTag{},
		&model.MetadataUserTag{},
		&model.Feed{},
		&model.FeedItem{},
		&model.Schedule{},
	); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("auto migrate: %w", err)
	}

	// Drop legacy unique index so multiple entries can share the same number
	// (e.g. different studios or censored vs uncensored collisions).
	if err := gormDB.Exec(`DROP INDEX IF EXISTS idx_metadata_number_nocase`).Error; err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("drop legacy metadata number unique index: %w", err)
	}
	if err := gormDB.Exec(
		`CREATE INDEX IF NOT EXISTS idx_metadata_number_lookup ON metadata (number COLLATE NOCASE)`,
	).Error; err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("create metadata number lookup index: %w", err)
	}

	// Drop legacy unique index on libraries.root_path so multiple remote (WebDAV/SMB)
	// libraries can share subpaths like "/" across different endpoints/shares.
	if err := gormDB.Exec(`DROP INDEX IF EXISTS idx_libraries_root_path`).Error; err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("drop legacy library root_path unique index: %w", err)
	}

	return gormDB, nil
}

// Close closes the underlying sql.DB connection pool.
func Close(gormDB *gorm.DB) error {
	if gormDB == nil {
		return nil
	}
	sqlDB, err := gormDB.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}
