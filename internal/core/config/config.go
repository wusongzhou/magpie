package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

const DefaultConfigFileName = "config.toml"

type AppConfig struct {
	Theme          string `toml:"theme" json:"theme"`
	CloseToTray    bool   `toml:"close_to_tray" json:"closeToTray"`
	ExternalPlayer string `toml:"external_player" json:"externalPlayer"`
}

type NetworkConfig struct {
	ProxyURL       string `toml:"proxy_url" json:"proxyUrl"`
	UserAgent      string `toml:"user_agent" json:"userAgent"`
	TimeoutSeconds int    `toml:"timeout_seconds" json:"timeoutSeconds"`
}

type ScrapingConfig struct {
	SiteOrder         []string            `toml:"site_order" json:"siteOrder"`
	ContentRoutes     map[string][]string `toml:"content_routes" json:"contentRoutes"`
	FieldPriority     map[string][]string `toml:"field_priority" json:"fieldPriority"`
	SiteCookies       map[string]string   `toml:"site_cookies" json:"siteCookies"`
	SiteTokens        map[string]string   `toml:"site_tokens" json:"siteTokens"`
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

type ACPConfig struct {
	Preset  string            `toml:"preset" json:"preset"`
	Command string            `toml:"command" json:"command"`
	Args    []string          `toml:"args" json:"args"`
	Model   string            `toml:"model" json:"model"`
	Env     map[string]string `toml:"env" json:"env"`
}

type Config struct {
	App         AppConfig         `toml:"app" json:"app"`
	Network     NetworkConfig     `toml:"network" json:"network"`
	Scraping    ScrapingConfig    `toml:"scraping" json:"scraping"`
	Watermark   WatermarkConfig   `toml:"watermark" json:"watermark"`
	MediaServer MediaServerConfig `toml:"media_server" json:"mediaServer"`
	ACP         ACPConfig         `toml:"acp" json:"acp"`
}

func DefaultContentRoutes() map[string][]string {
	return map[string][]string{
		"censored":   {"dmm", "javdb", "javbus", "jav321", "javlibrary", "airav", "iqqtv", "freejavbt", "xcity"},
		"uncensored": {"javdb", "javbus", "avsox", "1pondo", "caribbeancom", "10musume", "pacopacomama", "muramura", "heyzo", "h4610", "c0930", "h0930", "kin8", "freejavbt"},
		"fc2":        {"javdb", "fc2ppvdb", "fc2", "fc2club", "airav", "freejavbt"},
		"amateur":    {"mgstage", "dmm", "javdb", "javbus", "jav321"},
		"chinese":    {"iqqtv", "javdb", "airav", "freejavbt"},
		"western":    {"theporndb", "javdb", "freejavbt"},
		"hentai":     {"getchu", "dmm", "javdb"},
	}
}

func DefaultConfig() Config {
	return Config{
		App: AppConfig{
			Theme:       "light",
			CloseToTray: true,
		},
		Network: NetworkConfig{
			ProxyURL:       "",
			UserAgent:      "",
			TimeoutSeconds: 30,
		},
		Scraping: ScrapingConfig{
			SiteOrder:         []string{"dmm", "javdb", "javbus", "jav321"},
			ContentRoutes:     DefaultContentRoutes(),
			FieldPriority:     map[string][]string{},
			SiteCookies:       map[string]string{},
			SiteTokens:        map[string]string{},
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
		ACP: ACPConfig{
			Preset:  "codebuddy",
			Command: "codebuddy",
			Args:    []string{"--acp"},
			Model:   "",
			Env:     map[string]string{},
		},
	}
}

func normalize(cfg *Config) {
	if cfg.App.Theme != "light" && cfg.App.Theme != "dark" && cfg.App.Theme != "system" {
		cfg.App.Theme = "light"
	}
	cfg.App.ExternalPlayer = strings.TrimSpace(cfg.App.ExternalPlayer)
	cfg.Network.UserAgent = strings.TrimSpace(cfg.Network.UserAgent)
	if cfg.Network.TimeoutSeconds <= 0 {
		cfg.Network.TimeoutSeconds = 30
	}
	if cfg.Scraping.SiteOrder == nil {
		cfg.Scraping.SiteOrder = []string{"dmm", "javdb", "javbus", "jav321"}
	}
	if cfg.Scraping.ContentRoutes == nil {
		cfg.Scraping.ContentRoutes = DefaultContentRoutes()
	} else {
		for k, v := range DefaultContentRoutes() {
			if _, exists := cfg.Scraping.ContentRoutes[k]; !exists {
				cfg.Scraping.ContentRoutes[k] = v
			}
		}
	}
	if cfg.Scraping.FieldPriority == nil {
		cfg.Scraping.FieldPriority = map[string][]string{}
	}
	if cfg.Scraping.SiteCookies == nil {
		cfg.Scraping.SiteCookies = map[string]string{}
	}
	if cfg.Scraping.SiteTokens == nil {
		cfg.Scraping.SiteTokens = map[string]string{}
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
	if cfg.ACP.Preset == "" {
		cfg.ACP.Preset = "codebuddy"
	}
	cfg.ACP.Model = strings.TrimSpace(cfg.ACP.Model)
	if cfg.ACP.Command == "" {
		switch cfg.ACP.Preset {
		case "codex":
			cfg.ACP.Command = "npx"
			cfg.ACP.Args = []string{"-y", "@zed-industries/codex-acp"}
		case "gemini":
			cfg.ACP.Command = "gemini"
			cfg.ACP.Args = []string{"--acp"}
		case "codebuddy":
			cfg.ACP.Command = "codebuddy"
			cfg.ACP.Args = []string{"--acp"}
		}
	}
	if cfg.ACP.Args == nil {
		cfg.ACP.Args = []string{}
	}
	if cfg.ACP.Env == nil {
		cfg.ACP.Env = map[string]string{}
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
