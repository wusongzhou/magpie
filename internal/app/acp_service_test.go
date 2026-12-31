package app

import (
	"testing"

	"magpie/internal/core/config"
)

func TestBuildLaunchEnv(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Network.ProxyURL = "http://127.0.0.1:7897"
	cfg.ACP.Env = map[string]string{
		"CUSTOM_KEY": "val",
	}

	got := buildLaunchEnv(cfg)
	if got["CUSTOM_KEY"] != "val" {
		t.Fatalf("expected CUSTOM_KEY=val, got %q", got["CUSTOM_KEY"])
	}
	if got["HTTP_PROXY"] != "http://127.0.0.1:7897" || got["HTTPS_PROXY"] != "http://127.0.0.1:7897" {
		t.Fatalf("expected proxy inherited, got %+v", got)
	}

	// Explicit lowercase override must not be overwritten.
	cfg.ACP.Env["http_proxy"] = "http://custom:8080"
	got2 := buildLaunchEnv(cfg)
	if _, dup := got2["HTTP_PROXY"]; dup {
		t.Fatalf("did not expect duplicate HTTP_PROXY key: %+v", got2)
	}
	if got2["http_proxy"] != "http://custom:8080" {
		t.Fatalf("expected explicit http_proxy preserved, got %+v", got2)
	}
	if got2["HTTPS_PROXY"] != "http://127.0.0.1:7897" {
		t.Fatalf("expected HTTPS_PROXY inherited, got %+v", got2)
	}
}
