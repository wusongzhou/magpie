package app

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"magpie/internal/core/storage"
	"magpie/internal/model"
)

// OpenMediaFile opens a linked/indexed video (local, SMB UNC, or WebDAV URL).
// If ExternalPlayer is configured, it is used for all videos.
// For WebDAV HTTP(S) URLs, Basic Auth credentials are transiently embedded and
// common local players (PotPlayer / mpv / VLC) are auto-detected when unconfigured.
func (s *LibraryService) OpenMediaFile(fileID uint) error {
	mf, err := s.findMediaFile(fileID)
	if err != nil {
		return err
	}

	var playerPath string
	if s.getConfig != nil {
		playerPath = strings.TrimSpace(s.getConfig().App.ExternalPlayer)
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
			target = embedBasicAuthURL(target, lib.Username, lib.Password)
		}
		if playerPath == "" {
			playerPath = detectExternalPlayer()
		}
		if playerPath != "" {
			return launchWithPlayer(playerPath, target)
		}
		return launchLocalPath(target, false)
	}

	if strings.HasPrefix(mf.Path, `\\`) {
		if playerPath != "" {
			return launchWithPlayer(playerPath, mf.Path)
		}
		return launchLocalPath(mf.Path, false)
	}

	if info, err := os.Stat(mf.Path); err != nil || info.IsDir() {
		return fmt.Errorf("本地视频文件不存在或已被移动: %s", mf.Path)
	}
	if playerPath != "" {
		return launchWithPlayer(playerPath, mf.Path)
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

func embedBasicAuthURL(rawURL, username, password string) string {
	if strings.TrimSpace(username) == "" {
		return rawURL
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.User != nil {
		return rawURL
	}
	u.User = url.UserPassword(username, password)
	return u.String()
}

func detectExternalPlayer() string {
	if runtime.GOOS != "windows" {
		for _, bin := range []string{"mpv", "vlc"} {
			if p, err := exec.LookPath(bin); err == nil && p != "" {
				return p
			}
		}
		return ""
	}
	var candidates []string
	for _, envName := range []string{"PROGRAMFILES", "PROGRAMFILES(X86)", "LOCALAPPDATA"} {
		root := strings.TrimSpace(os.Getenv(envName))
		if root == "" {
			continue
		}
		candidates = append(candidates,
			filepath.Join(root, "DAUM", "PotPlayer", "PotPlayerMini64.exe"),
			filepath.Join(root, "DAUM", "PotPlayer", "PotPlayerMini.exe"),
			filepath.Join(root, "Programs", "PotPlayer", "PotPlayerMini64.exe"),
			filepath.Join(root, "Programs", "PotPlayer", "PotPlayerMini.exe"),
		)
	}
	if p, err := exec.LookPath("mpv"); err == nil && p != "" {
		candidates = append(candidates, p)
	}
	for _, envName := range []string{"PROGRAMFILES", "PROGRAMFILES(X86)"} {
		root := strings.TrimSpace(os.Getenv(envName))
		if root == "" {
			continue
		}
		candidates = append(candidates,
			filepath.Join(root, "mpv", "mpv.exe"),
			filepath.Join(root, "VideoLAN", "VLC", "vlc.exe"),
		)
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

func launchWithPlayer(playerPath, target string) error {
	cmd := exec.Command(playerPath, target)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动外部播放器失败 (%s): %w", filepath.Base(playerPath), err)
	}
	_ = cmd.Process.Release()
	return nil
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
