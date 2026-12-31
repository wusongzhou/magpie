//go:build windows

package updater

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

// LaunchInstaller starts the downloaded Windows update package.
// Returns shouldQuit=true when the MSI installer will replace the running binary.
func LaunchInstaller(installerPath string) (shouldQuit bool, err error) {
	ext := strings.ToLower(filepath.Ext(installerPath))
	switch ext {
	case ".msi":
		cmd := exec.Command("msiexec.exe", "/i", installerPath, "/passive", "/norestart", "AUTO_LAUNCH=1")
		if err := cmd.Start(); err != nil {
			return false, fmt.Errorf("启动 MSI 安装向导失败: %w", err)
		}
		_ = cmd.Process.Release()
		return true, nil
	case ".zip":
		cmd := exec.Command("explorer.exe", "/select,"+installerPath)
		if err := cmd.Start(); err != nil {
			return false, fmt.Errorf("打开安装包目录失败: %w", err)
		}
		_ = cmd.Process.Release()
		return false, nil
	default:
		cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", installerPath)
		if err := cmd.Start(); err != nil {
			return false, fmt.Errorf("打开安装包失败: %w", err)
		}
		_ = cmd.Process.Release()
		return false, nil
	}
}

// OpenURL opens an http(s) URL in the default Windows browser.
func OpenURL(rawURL string) error {
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", rawURL)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("打开浏览器失败: %w", err)
	}
	_ = cmd.Process.Release()
	return nil
}
