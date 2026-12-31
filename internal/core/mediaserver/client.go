package mediaserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"magpie/internal/core/config"
)

type ServerInfo struct {
	ServerName string `json:"ServerName"`
	Version    string `json:"Version"`
}

// Client talks directly to an Emby or Jellyfin server (bypassing scraping proxies).
type Client struct {
	cfg        config.MediaServerConfig
	httpClient *http.Client
}

func NewClient(cfg config.MediaServerConfig) *Client {
	return &Client{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

func (c *Client) Enabled() bool {
	return strings.TrimSpace(c.cfg.URL) != "" && strings.TrimSpace(c.cfg.APIKey) != ""
}

func (c *Client) baseURL() string {
	return strings.TrimRight(strings.TrimSpace(c.cfg.URL), "/")
}

func (c *Client) TestConnection(ctx context.Context) (*ServerInfo, error) {
	if !c.Enabled() {
		return nil, fmt.Errorf("请先填写媒体服务器地址与 API Key")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL()+"/System/Info", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Emby-Token", strings.TrimSpace(c.cfg.APIKey))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("连接失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("API Key 认证失败 (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("服务器返回 HTTP %d", resp.StatusCode)
	}

	var info ServerInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return &ServerInfo{ServerName: c.cfg.Type}, nil
	}
	return &info, nil
}

// RefreshLibrary triggers a media library scan on Emby / Jellyfin.
func (c *Client) RefreshLibrary(ctx context.Context) error {
	if !c.Enabled() {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL()+"/Library/Refresh", nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Emby-Token", strings.TrimSpace(c.cfg.APIKey))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("触发媒体库刷新失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("媒体服务器刷新返回 HTTP %d", resp.StatusCode)
	}
	return nil
}
