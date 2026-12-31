//go:build !windows

package updater

import (
	"fmt"
	"os/exec"
	"runtime"
)

// LaunchInstaller returns the downloaded installer path on non-Windows platforms.
// On Android, the native shell invokes FileProvider + ACTION_VIEW on the returned APK path.
func LaunchInstaller(installerPath string) (shouldQuit bool, err error) {
	if runtime.GOOS == "android" {
		return false, nil
	}
	if runtime.GOOS == "darwin" {
		cmd := exec.Command("open", installerPath)
		if err := cmd.Start(); err != nil {
			return false, err
		}
		_ = cmd.Process.Release()
		return false, nil
	}
	return false, fmt.Errorf("请手动安装已下载的文件: %s", installerPath)
}

// OpenURL opens an http(s) URL in the default browser on non-Windows platforms.
func OpenURL(rawURL string) error {
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.Command("open", rawURL)
	} else {
		cmd = exec.Command("xdg-open", rawURL)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	return nil
}
