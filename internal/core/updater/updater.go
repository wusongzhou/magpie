package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultRepoOwner  = "wusongzhou"
	DefaultRepoName   = "magpie"
	DefaultManifest   = "https://github.com/" + DefaultRepoOwner + "/" + DefaultRepoName + "/releases/latest/download/latest.json"
	DefaultReleaseAPI = "https://api.github.com/repos/" + DefaultRepoOwner + "/" + DefaultRepoName + "/releases/latest"
	DefaultReleaseURL = "https://github.com/" + DefaultRepoOwner + "/" + DefaultRepoName + "/releases/latest"
)

var errNotFound = errors.New("not found")

// Asset describes a single downloadable platform package in latest.json.
type Asset struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// Manifest is the static update metadata file uploaded to GitHub Releases as latest.json.
type Manifest struct {
	Version     string           `json:"version"`
	PublishedAt string           `json:"publishedAt"`
	Notes       string           `json:"notes"`
	ReleaseURL  string           `json:"releaseUrl"`
	Assets      map[string]Asset `json:"assets"`
}

// CheckResult is returned to the UI after checking for updates.
type CheckResult struct {
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion"`
	HasUpdate      bool   `json:"hasUpdate"`
	PublishedAt    string `json:"publishedAt"`
	Notes          string `json:"notes"`
	ReleaseURL     string `json:"releaseUrl"`
	AssetKey       string `json:"assetKey"`
	AssetName      string `json:"assetName"`
	DownloadURL    string `json:"downloadUrl"`
	SHA256         string `json:"sha256"`
	Size           int64  `json:"size"`
	IsPortable     bool   `json:"isPortable"`
}

// Options configures update checks (primarily for testing and proxy routing).
type Options struct {
	ManifestURL   string
	ReleaseAPIURL string
	ProxyURL      string
	GitHubToken   string
	GOOS          string
	GOARCH        string
	IsPortable    bool
	Client        *http.Client
}

// IsPortableInstall detects whether Magpie is running in portable mode (portable.flag next to exe).
func IsPortableInstall() bool {
	exePath, err := os.Executable()
	if err != nil {
		return false
	}
	exeDir := filepath.Dir(exePath)
	_, err = os.Stat(filepath.Join(exeDir, "portable.flag"))
	return err == nil
}

// CompareVersions compares two SemVer strings (with or without leading "v").
// Returns -1 if current < latest, 0 if equal, +1 if current > latest.
func CompareVersions(current, latest string) int {
	a := parseSemVer(current)
	b := parseSemVer(latest)
	for i := 0; i < 3; i++ {
		if a.nums[i] < b.nums[i] {
			return -1
		}
		if a.nums[i] > b.nums[i] {
			return 1
		}
	}
	// Stable release > pre-release (e.g. 1.0.0 > 1.0.0-beta.1).
	if a.pre == "" && b.pre != "" {
		return 1
	}
	if a.pre != "" && b.pre == "" {
		return -1
	}
	if a.pre < b.pre {
		return -1
	}
	if a.pre > b.pre {
		return 1
	}
	return 0
}

type semVer struct {
	nums [3]int
	pre  string
}

func parseSemVer(raw string) semVer {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	var sv semVer
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		sv.pre = s[idx+1:]
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	for i := 0; i < len(parts) && i < 3; i++ {
		if n, err := strconv.Atoi(strings.TrimSpace(parts[i])); err == nil && n >= 0 {
			sv.nums[i] = n
		}
	}
	return sv
}

// SelectAssetKeys returns candidate asset keys in preference order for the given platform.
func SelectAssetKeys(goos, goarch string, isPortable bool) []string {
	switch goos {
	case "windows":
		arch := goarch
		if arch == "" {
			arch = "amd64"
		}
		if isPortable {
			return []string{
				fmt.Sprintf("windows-%s-zip", arch),
				fmt.Sprintf("windows-%s-msi", arch),
			}
		}
		return []string{
			fmt.Sprintf("windows-%s-msi", arch),
			fmt.Sprintf("windows-%s-zip", arch),
		}
	case "android":
		if goarch == "arm64" {
			return []string{"android-arm64-apk", "android-universal-apk"}
		}
		return []string{"android-universal-apk", "android-arm64-apk"}
	default:
		return []string{fmt.Sprintf("%s-%s", goos, goarch)}
	}
}

func buildHTTPClient(proxyURL string, timeout time.Duration) (*http.Client, error) {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if p := strings.TrimSpace(proxyURL); p != "" {
		u, err := url.Parse(p)
		if err != nil {
			return nil, fmt.Errorf("无效的代理地址: %w", err)
		}
		tr.Proxy = http.ProxyURL(u)
	}
	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
	}, nil
}

// Check queries latest.json (falling back to GitHub Releases API when latest.json is absent)
// and compares against currentVersion.
func Check(ctx context.Context, currentVersion string, opts Options) (*CheckResult, error) {
	client := opts.Client
	if client == nil {
		var err error
		client, err = buildHTTPClient(opts.ProxyURL, 20*time.Second)
		if err != nil {
			return nil, err
		}
	}
	manifestURL := strings.TrimSpace(opts.ManifestURL)
	if manifestURL == "" {
		manifestURL = DefaultManifest
	}
	apiURL := strings.TrimSpace(opts.ReleaseAPIURL)
	if apiURL == "" {
		apiURL = DefaultReleaseAPI
	}
	goos := opts.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	goarch := opts.GOARCH
	if goarch == "" {
		goarch = runtime.GOARCH
	}

	token := strings.TrimSpace(opts.GitHubToken)
	if token == "" {
		token = strings.TrimSpace(os.Getenv("MAGPIE_GITHUB_TOKEN"))
	}
	if token == "" {
		token = strings.TrimSpace(os.Getenv("GITHUB_TOKEN"))
	}

	manifest, err := fetchManifest(ctx, client, manifestURL)
	if err != nil {
		// Fallback to GitHub Releases API (handles older releases without latest.json).
		apiManifest, apiErr := fetchGitHubReleaseAPI(ctx, client, apiURL, token)
		if apiErr != nil && errors.Is(apiErr, errNotFound) && strings.HasSuffix(apiURL, "/releases/latest") {
			listURL := strings.TrimSuffix(apiURL, "/latest") + "?per_page=5"
			apiManifest, apiErr = fetchGitHubReleaseListAPI(ctx, client, listURL, token)
		}
		if apiErr != nil {
			if errors.Is(err, errNotFound) && errors.Is(apiErr, errNotFound) {
				return nil, fmt.Errorf("未找到公开的发布版本（仓库尚未发布 Release 或当前为私有仓库）")
			}
			return nil, fmt.Errorf("检查更新失败: %w", apiErr)
		}
		manifest = apiManifest
	}

	releaseURL := strings.TrimSpace(manifest.ReleaseURL)
	if releaseURL == "" {
		releaseURL = DefaultReleaseURL
	}

	res := &CheckResult{
		CurrentVersion: normalizeDisplayVersion(currentVersion),
		LatestVersion:  normalizeDisplayVersion(manifest.Version),
		HasUpdate:      CompareVersions(currentVersion, manifest.Version) < 0,
		PublishedAt:    manifest.PublishedAt,
		Notes:          strings.TrimSpace(manifest.Notes),
		ReleaseURL:     releaseURL,
		IsPortable:     opts.IsPortable,
	}

	for _, key := range SelectAssetKeys(goos, goarch, opts.IsPortable) {
		if asset, ok := manifest.Assets[key]; ok && strings.TrimSpace(asset.URL) != "" {
			res.AssetKey = key
			res.AssetName = asset.Name
			if res.AssetName == "" {
				res.AssetName = filepath.Base(asset.URL)
			}
			res.DownloadURL = asset.URL
			res.SHA256 = strings.ToLower(strings.TrimSpace(asset.SHA256))
			res.Size = asset.Size
			break
		}
	}

	return res, nil
}

func normalizeDisplayVersion(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return "v0.0.0"
	}
	if !strings.HasPrefix(v, "v") && !strings.HasPrefix(v, "V") {
		return "v" + v
	}
	return "v" + strings.TrimPrefix(strings.TrimPrefix(v, "v"), "V")
}

func fetchManifest(ctx context.Context, client *http.Client, targetURL string) (*Manifest, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Magpie-Updater")
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("HTTP 404: %w", errNotFound)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var m Manifest
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&m); err != nil {
		return nil, fmt.Errorf("解析版本清单失败: %w", err)
	}
	if strings.TrimSpace(m.Version) == "" {
		return nil, fmt.Errorf("版本清单缺少 version 字段")
	}
	return &m, nil
}

type ghReleaseResp struct {
	TagName     string `json:"tag_name"`
	Body        string `json:"body"`
	HTMLURL     string `json:"html_url"`
	PublishedAt string `json:"published_at"`
	Draft       bool   `json:"draft"`
	Assets      []struct {
		Name               string `json:"name"`
		Size               int64  `json:"size"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

func releaseToManifest(rel ghReleaseResp) (*Manifest, error) {
	if strings.TrimSpace(rel.TagName) == "" {
		return nil, fmt.Errorf("未找到发布版本: %w", errNotFound)
	}

	assets := make(map[string]Asset)
	for _, a := range rel.Assets {
		lower := strings.ToLower(a.Name)
		entry := Asset{
			Name: a.Name,
			URL:  a.BrowserDownloadURL,
			Size: a.Size,
		}
		switch {
		case strings.HasSuffix(lower, ".msi") && strings.Contains(lower, "amd64"):
			assets["windows-amd64-msi"] = entry
		case strings.HasSuffix(lower, ".zip") && strings.Contains(lower, "windows") && strings.Contains(lower, "amd64"):
			assets["windows-amd64-zip"] = entry
		case strings.HasSuffix(lower, ".apk") && strings.Contains(lower, "arm64"):
			assets["android-arm64-apk"] = entry
		case strings.HasSuffix(lower, ".apk"):
			assets["android-universal-apk"] = entry
		}
	}

	return &Manifest{
		Version:     rel.TagName,
		PublishedAt: rel.PublishedAt,
		Notes:       rel.Body,
		ReleaseURL:  rel.HTMLURL,
		Assets:      assets,
	}, nil
}

func fetchGitHubReleaseAPI(ctx context.Context, client *http.Client, apiURL, token string) (*Manifest, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Magpie-Updater")
	req.Header.Set("Accept", "application/vnd.github+json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("GitHub API HTTP 404: %w", errNotFound)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API HTTP %d", resp.StatusCode)
	}
	var rel ghReleaseResp
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&rel); err != nil {
		return nil, err
	}
	return releaseToManifest(rel)
}

func fetchGitHubReleaseListAPI(ctx context.Context, client *http.Client, listURL, token string) (*Manifest, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, listURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Magpie-Updater")
	req.Header.Set("Accept", "application/vnd.github+json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("GitHub API HTTP 404: %w", errNotFound)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API HTTP %d", resp.StatusCode)
	}
	var list []ghReleaseResp
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&list); err != nil {
		return nil, err
	}
	for _, rel := range list {
		if rel.Draft || strings.TrimSpace(rel.TagName) == "" {
			continue
		}
		return releaseToManifest(rel)
	}
	return nil, fmt.Errorf("未找到发布版本: %w", errNotFound)
}

// Download streams the update installer to destDir/fileName, verifying SHA256 when provided.
func Download(
	ctx context.Context,
	downloadURL string,
	expectedSHA256 string,
	destDir string,
	fileName string,
	proxyURL string,
	client *http.Client,
	onProgress func(downloaded, total int64),
) (string, error) {
	if strings.TrimSpace(downloadURL) == "" {
		return "", fmt.Errorf("下载地址为空")
	}
	if client == nil {
		var err error
		client, err = buildHTTPClient(proxyURL, 0)
		if err != nil {
			return "", err
		}
	}

	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", fmt.Errorf("创建下载目录失败: %w", err)
	}

	safeName := filepath.Base(strings.TrimSpace(fileName))
	if safeName == "" || safeName == "." || safeName == "/" {
		safeName = "magpie-update.bin"
	}
	finalPath := filepath.Join(destDir, safeName)
	partPath := finalPath + ".part"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Magpie-Updater")

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("下载更新包失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("下载更新包失败 (HTTP %d)", resp.StatusCode)
	}

	f, err := os.Create(partPath)
	if err != nil {
		return "", fmt.Errorf("创建临时文件失败: %w", err)
	}

	hasher := sha256.New()
	total := resp.ContentLength
	var downloaded int64
	buf := make([]byte, 32*1024)
	lastReport := time.Now()

	for {
		n, rErr := resp.Body.Read(buf)
		if n > 0 {
			if _, wErr := f.Write(buf[:n]); wErr != nil {
				_ = f.Close()
				_ = os.Remove(partPath)
				return "", fmt.Errorf("写入文件失败: %w", wErr)
			}
			_, _ = hasher.Write(buf[:n])
			downloaded += int64(n)
			if onProgress != nil && (time.Since(lastReport) >= 120*time.Millisecond || rErr == io.EOF) {
				onProgress(downloaded, total)
				lastReport = time.Now()
			}
		}
		if rErr == io.EOF {
			break
		}
		if rErr != nil {
			_ = f.Close()
			_ = os.Remove(partPath)
			return "", fmt.Errorf("读取更新包失败: %w", rErr)
		}
	}

	if err := f.Close(); err != nil {
		_ = os.Remove(partPath)
		return "", err
	}
	if onProgress != nil {
		onProgress(downloaded, total)
	}

	expected := strings.ToLower(strings.TrimSpace(expectedSHA256))
	if expected != "" {
		actual := hex.EncodeToString(hasher.Sum(nil))
		if actual != expected {
			_ = os.Remove(partPath)
			return "", fmt.Errorf("安装包 SHA256 校验失败，文件可能已损坏")
		}
	}

	_ = os.Remove(finalPath)
	if err := os.Rename(partPath, finalPath); err != nil {
		_ = os.Remove(partPath)
		return "", fmt.Errorf("保存安装包失败: %w", err)
	}
	return finalPath, nil
}
