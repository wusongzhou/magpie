package app

import (
	"context"
	"fmt"
	"runtime"

	"gorm.io/gorm"

	"magpie/internal/core/applog"
	"magpie/internal/core/config"
	"magpie/internal/core/mediaserver"
	"magpie/internal/core/resource"
	"magpie/internal/model"
)

// AppVersion is injected at build time via -ldflags "-X magpie/internal/app.AppVersion=vX.Y.Z".
var AppVersion = "0.1.0"

type AppInfo struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	DataDir   string `json:"dataDir"`
	DBPath    string `json:"dbPath"`
	GoVersion string `json:"goVersion"`
	OS        string `json:"os"`
}

type DashboardStats struct {
	MetadataCount  int64 `json:"metadataCount"`
	MediaFileCount int64 `json:"mediaFileCount"`
	LibraryCount   int64 `json:"libraryCount"`
	TaskCount      int64 `json:"taskCount"`
	ResourceCount  int64 `json:"resourceCount"`
	UnlinkedFiles  int64 `json:"unlinkedFiles"`
}

type SystemService struct {
	db       *gorm.DB
	resStore *resource.Store
	dataDir  string
	dbPath   string
}

func NewSystemService(db *gorm.DB, resStore *resource.Store, dataDir string, dbPath string) *SystemService {
	return &SystemService{
		db:       db,
		resStore: resStore,
		dataDir:  dataDir,
		dbPath:   dbPath,
	}
}

func (s *SystemService) GetAppInfo() AppInfo {
	return AppInfo{
		Name:      "Magpie",
		Version:   AppVersion,
		DataDir:   s.dataDir,
		DBPath:    s.dbPath,
		GoVersion: runtime.Version(),
		OS:        runtime.GOOS,
	}
}

func (s *SystemService) GetDashboardStats() (DashboardStats, error) {
	var stats DashboardStats
	if err := s.db.Model(&model.Metadata{}).Count(&stats.MetadataCount).Error; err != nil {
		return stats, err
	}
	if err := s.db.Model(&model.MediaFile{}).Count(&stats.MediaFileCount).Error; err != nil {
		return stats, err
	}
	if err := s.db.Model(&model.MediaFile{}).Where("metadata_id IS NULL").Count(&stats.UnlinkedFiles).Error; err != nil {
		return stats, err
	}
	if err := s.db.Model(&model.Library{}).Count(&stats.LibraryCount).Error; err != nil {
		return stats, err
	}
	if err := s.db.Model(&model.Task{}).Count(&stats.TaskCount).Error; err != nil {
		return stats, err
	}
	if err := s.db.Model(&model.Resource{}).Count(&stats.ResourceCount).Error; err != nil {
		return stats, err
	}
	return stats, nil
}

func (s *SystemService) CleanupUnusedResources() (resource.CleanupResult, error) {
	if s.resStore == nil {
		return resource.CleanupResult{}, nil
	}
	return s.resStore.CleanupUnused()
}

func (s *SystemService) TestMediaServer(cfg config.MediaServerConfig) (string, error) {
	client := mediaserver.NewClient(cfg)
	info, err := client.TestConnection(context.Background())
	if err != nil {
		applog.Warn("mediaserver", "连接测试失败: %v", err)
		return "", err
	}
	if info.ServerName != "" {
		msg := fmt.Sprintf("%s %s", info.ServerName, info.Version)
		applog.Info("mediaserver", "连接测试成功: %s", msg)
		return msg, nil
	}
	applog.Info("mediaserver", "连接测试成功")
	return "连接成功", nil
}

func (s *SystemService) ListLogs(level string, module string, keyword string, limit int) []applog.Entry {
	return applog.List(level, module, keyword, limit)
}

func (s *SystemService) ClearLogs() error {
	applog.Clear()
	applog.Info("system", "日志已清空")
	return nil
}
