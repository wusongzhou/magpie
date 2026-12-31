package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

const DefaultConfigFileName = "config.toml"

type AppConfig struct {
	Theme       string `toml:"theme" json:"theme"`
	CloseToTray bool   `toml:"close_to_tray" json:"closeToTray"`
}

type NetworkConfig struct {
	ProxyURL       string `toml:"proxy_url" json:"proxyUrl"`
	TimeoutSeconds int    `toml:"timeout_seconds" json:"timeoutSeconds"`
}

type ScrapingConfig struct {
	SiteOrder         []string            `toml:"site_order" json:"siteOrder"`
	FieldPriority     map[string][]string `toml:"field_priority" json:"fieldPriority"`
	SiteCookies       map[string]string   `toml:"site_cookies" json:"siteCookies"`
	SiteMirrors       map[string]string   `toml:"site_mirrors" json:"siteMirrors"`
	DownloadResources []string            `toml:"download_resources" json:"downloadResources"`
}

type WatermarkConfig struct {
	Enabled  bool    `toml:"enabled" json:"enabled"`
	Position string  `toml:"position" json:"position"`
	Scale    float64 `toml:"scale" json:"scale"`
}

type MediaServerConfig struct {
	Type             string `toml:"type" json:"type"`
	URL              string `toml:"url" json:"url"`
	APIKey           string `toml:"api_key" json:"apiKey"`
	NotifyOnOrganize bool   `toml:"notify_on_organize" json:"notifyOnOrganize"`
}

type Config struct {
	App         AppConfig         `toml:"app" json:"app"`
	Network     NetworkConfig     `toml:"network" json:"network"`
	Scraping    ScrapingConfig    `toml:"scraping" json:"scraping"`
	Watermark   WatermarkConfig   `toml:"watermark" json:"watermark"`
	MediaServer MediaServerConfig `toml:"media_server" json:"mediaServer"`
}

func DefaultConfig() Config {
	return Config{
		App: AppConfig{
			Theme:       "light",
			CloseToTray: true,
		},
		Network: NetworkConfig{
			ProxyURL:       "",
			TimeoutSeconds: 30,
		},
		Scraping: ScrapingConfig{
			SiteOrder:         []string{"javdb", "javbus", "jav321"},
			FieldPriority:     map[string][]string{},
			SiteCookies:       map[string]string{},
			SiteMirrors:       map[string]string{},
			DownloadResources: []string{"poster", "thumb"},
		},
		Watermark: WatermarkConfig{
			Enabled:  false,
			Position: "top-left",
			Scale:    0.08,
		},
		MediaServer: MediaServerConfig{
			Type:             "",
			URL:              "",
			APIKey:           "",
			NotifyOnOrganize: false,
		},
	}
}

func normalize(cfg *Config) {
	if cfg.App.Theme != "light" && cfg.App.Theme != "dark" && cfg.App.Theme != "system" {
		cfg.App.Theme = "light"
	}
	if cfg.Network.TimeoutSeconds <= 0 {
		cfg.Network.TimeoutSeconds = 30
	}
	if cfg.Scraping.SiteOrder == nil {
		cfg.Scraping.SiteOrder = []string{"javdb", "javbus", "jav321"}
	}
	if cfg.Scraping.FieldPriority == nil {
		cfg.Scraping.FieldPriority = map[string][]string{}
	}
	if cfg.Scraping.SiteCookies == nil {
		cfg.Scraping.SiteCookies = map[string]string{}
	}
	if cfg.Scraping.SiteMirrors == nil {
		cfg.Scraping.SiteMirrors = map[string]string{}
	}
	if cfg.Scraping.DownloadResources == nil {
		cfg.Scraping.DownloadResources = []string{}
	}
	switch cfg.Watermark.Position {
	case "top-left", "top-right", "bottom-left", "bottom-right":
	default:
		cfg.Watermark.Position = "top-left"
	}
	if cfg.Watermark.Scale < 0.03 || cfg.Watermark.Scale > 0.25 {
		cfg.Watermark.Scale = 0.08
	}
}

// LoadOrCreate loads config.toml from dataDir, creating a default file if it does not exist.
func LoadOrCreate(dataDir string) (Config, string, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return Config{}, "", fmt.Errorf("create data dir: %w", err)
	}
	cfgPath := filepath.Join(dataDir, DefaultConfigFileName)

	cfg := DefaultConfig()
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if saveErr := Save(cfgPath, cfg); saveErr != nil {
				return Config{}, "", saveErr
			}
			return cfg, cfgPath, nil
		}
		return Config{}, "", fmt.Errorf("read config: %w", err)
	}

	if _, err := toml.Decode(string(data), &cfg); err != nil {
		return Config{}, "", fmt.Errorf("decode config: %w", err)
	}
	normalize(&cfg)
	return cfg, cfgPath, nil
}

// Save writes cfg to path atomically via a temporary file.
func Save(path string, cfg Config) error {
	normalize(&cfg)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(cfg); err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, buf.Bytes(), 0o644); err != nil {
		return fmt.Errorf("write temp config: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("replace config: %w", err)
	}
	return nil
}
