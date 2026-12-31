package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"gorm.io/gorm"

	"magpie/internal/core/applog"
	"magpie/internal/core/config"
	"magpie/internal/core/mediaserver"
	"magpie/internal/core/resource"
	"magpie/internal/core/updater"
	"magpie/internal/model"
)

type UpdateProgress struct {
	Downloaded int64 `json:"downloaded"`
	Total      int64 `json:"total"`
	Percent    int   `json:"percent"`
}

type InstallUpdateRequest struct {
	DownloadURL string `json:"downloadUrl"`
	AssetName   string `json:"assetName"`
	SHA256      string `json:"sha256"`
}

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
	db           *gorm.DB
	resStore     *resource.Store
	dataDir      string
	dbPath       string
	getCfg       func() config.Config
	emitProgress func(UpdateProgress)
	quit         func()
}

func NewSystemService(db *gorm.DB, resStore *resource.Store, dataDir string, dbPath string) *SystemService {
	return &SystemService{
		db:       db,
		resStore: resStore,
		dataDir:  dataDir,
		dbPath:   dbPath,
	}
}

func SetSystemServiceHooks(s *SystemService, getCfg func() config.Config, emitProgress func(UpdateProgress), quit func()) {
	if s == nil {
		return
	}
	s.getCfg = getCfg
	s.emitProgress = emitProgress
	s.quit = quit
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

// CheckForUpdate queries the latest release manifest (or GitHub Releases API fallback)
// using the configured network proxy and returns version comparison + platform asset info.
func (s *SystemService) CheckForUpdate() (*updater.CheckResult, error) {
	proxyURL := ""
	if s.getCfg != nil {
		proxyURL = s.getCfg().Network.ProxyURL
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	res, err := updater.Check(ctx, AppVersion, updater.Options{
		ProxyURL:   proxyURL,
		IsPortable: updater.IsPortableInstall(),
	})
	if err != nil {
		applog.Warn("updater", "检查更新失败: %v", err)
		return nil, err
	}
	applog.Info("updater", "检查更新完成：当前 %s，最新 %s，有更新=%v", res.CurrentVersion, res.LatestVersion, res.HasUpdate)
	return res, nil
}

// DownloadAndInstallUpdate downloads the update package, verifies SHA256,
// and launches the platform installer (MSI on Windows, returns APK path on Android).
func (s *SystemService) DownloadAndInstallUpdate(req InstallUpdateRequest) (string, error) {
	proxyURL := ""
	if s.getCfg != nil {
		proxyURL = s.getCfg().Network.ProxyURL
	}
	destDir := filepath.Join(os.TempDir(), "MagpieUpdate")
	if runtime.GOOS == "android" && strings.TrimSpace(s.dataDir) != "" {
		destDir = filepath.Join(s.dataDir, "updates")
	}
	applog.Info("updater", "开始下载更新包: %s", req.AssetName)

	filePath, err := updater.Download(
		context.Background(),
		req.DownloadURL,
		req.SHA256,
		destDir,
		req.AssetName,
		proxyURL,
		nil,
		func(downloaded, total int64) {
			if s.emitProgress == nil {
				return
			}
			pct := 0
			if total > 0 {
				pct = int((downloaded * 100) / total)
				if pct > 100 {
					pct = 100
				}
			}
			s.emitProgress(UpdateProgress{
				Downloaded: downloaded,
				Total:      total,
				Percent:    pct,
			})
		},
	)
	if err != nil {
		applog.Warn("updater", "下载更新失败: %v", err)
		return "", err
	}
	applog.Info("updater", "更新包下载并校验完成: %s", filePath)

	shouldQuit, err := updater.LaunchInstaller(filePath)
	if err != nil {
		applog.Warn("updater", "启动安装程序失败: %v", err)
		return "", err
	}
	if shouldQuit && s.quit != nil {
		go func() {
			time.Sleep(400 * time.Millisecond)
			s.quit()
		}()
	}
	return filePath, nil
}

// OpenExternalURL opens an http(s) URL in the OS default browser.
func (s *SystemService) OpenExternalURL(rawURL string) error {
	trimmed := strings.TrimSpace(rawURL)
	lower := strings.ToLower(trimmed)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return fmt.Errorf("仅支持打开 http/https 链接")
	}
	return updater.OpenURL(trimmed)
}
