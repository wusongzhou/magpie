package config

import (
	"os"
	"testing"
)

func TestLoadOrCreateAndSaveRoundTrip(t *testing.T) {
	tmpDir := t.TempDir()

	cfg, cfgPath, err := LoadOrCreate(tmpDir)
	if err != nil {
		t.Fatalf("LoadOrCreate failed: %v", err)
	}
	if _, err := os.Stat(cfgPath); err != nil {
		t.Fatalf("expected config file to exist at %s: %v", cfgPath, err)
	}
	if cfg.App.Theme != "light" || !cfg.App.CloseToTray || cfg.Network.TimeoutSeconds != 30 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}

	cfg.App.Theme = "dark"
	cfg.App.CloseToTray = false
	cfg.Network.ProxyURL = "http://127.0.0.1:7890"
	cfg.Network.TimeoutSeconds = 45
	cfg.Scraping.SiteOrder = []string{"javbus", "javdb"}

	if err := Save(cfgPath, cfg); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	reloaded, _, err := LoadOrCreate(tmpDir)
	if err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	if reloaded.App.Theme != "dark" || reloaded.App.CloseToTray {
		t.Fatalf("unexpected reloaded app config: %+v", reloaded.App)
	}
	if reloaded.Network.ProxyURL != "http://127.0.0.1:7890" || reloaded.Network.TimeoutSeconds != 45 {
		t.Fatalf("unexpected reloaded network config: %+v", reloaded.Network)
	}
	if len(reloaded.Scraping.SiteOrder) != 2 || reloaded.Scraping.SiteOrder[0] != "javbus" {
		t.Fatalf("unexpected reloaded site order: %+v", reloaded.Scraping.SiteOrder)
	}
}
