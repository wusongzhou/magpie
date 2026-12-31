package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"magpie/internal/core/storage"
	"magpie/internal/model"
)

// OpenMediaFile opens a linked/indexed video (local, SMB UNC, or WebDAV URL) with the OS default player.
func (s *LibraryService) OpenMediaFile(fileID uint) error {
	mf, err := s.findMediaFile(fileID)
	if err != nil {
		return err
	}
	lower := strings.ToLower(mf.Path)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		target := mf.Path
		var lib model.Library
		if s.db.First(&lib, mf.LibraryID).Error == nil {
			if fsBackend, openErr := storage.OpenForLibrary(lib); openErr == nil {
				target = fsBackend.PlaybackURL(mf.Path)
				_ = fsBackend.Close()
			}
		}
		return launchLocalPath(target, false)
	}
	if strings.HasPrefix(mf.Path, `\\`) {
		return launchLocalPath(mf.Path, false)
	}
	if info, err := os.Stat(mf.Path); err != nil || info.IsDir() {
		return fmt.Errorf("本地视频文件不存在或已被移动: %s", mf.Path)
	}
	return launchLocalPath(mf.Path, false)
}

// OpenMediaFolder opens the containing directory (selecting the file on Windows/macOS).
func (s *LibraryService) OpenMediaFolder(fileID uint) error {
	mf, err := s.findMediaFile(fileID)
	if err != nil {
		return err
	}
	lower := strings.ToLower(mf.Path)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		parent := mf.Path
		if idx := strings.LastIndex(parent, "/"); idx > 0 {
			parent = parent[:idx+1]
		}
		return launchLocalPath(parent, false)
	}
	if strings.HasPrefix(mf.Path, `\\`) {
		return launchLocalPath(mf.Path, true)
	}
	if _, err := os.Stat(mf.Path); err != nil {
		if _, dirErr := os.Stat(filepath.Dir(mf.Path)); dirErr != nil {
			return fmt.Errorf("目录不存在: %s", filepath.Dir(mf.Path))
		}
	}
	return launchLocalPath(mf.Path, true)
}

func (s *LibraryService) findMediaFile(fileID uint) (*model.MediaFile, error) {
	var mf model.MediaFile
	if err := s.db.First(&mf, fileID).Error; err != nil {
		return nil, fmt.Errorf("未找到 ID=%d 的本地文件", fileID)
	}
	if mf.Path == "" {
		return nil, fmt.Errorf("文件路径为空")
	}
	return &mf, nil
}

// launchLocalPath opens a file or folder via the platform shell without cmd.exe.
func launchLocalPath(target string, reveal bool) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		if reveal {
			cmd = exec.Command("explorer.exe", "/select,"+target)
		} else {
			// rundll32 url.dll,FileProtocolHandler delegates to the default associated app.
			cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", target)
		}
	case "darwin":
		if reveal {
			cmd = exec.Command("open", "-R", target)
		} else {
			cmd = exec.Command("open", target)
		}
	default:
		if reveal {
			cmd = exec.Command("xdg-open", filepath.Dir(target))
		} else {
			cmd = exec.Command("xdg-open", target)
		}
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动系统播放器失败: %w", err)
	}
	_ = cmd.Process.Release()
	return nil
}
