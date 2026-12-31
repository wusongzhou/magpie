package mediaserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"magpie/internal/core/config"
)

func TestMediaServerClient(t *testing.T) {
	refreshed := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Emby-Token") != "secret-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/System/Info":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ServerName":"MyJellyfin","Version":"10.10.0"}`))
		case "/Library/Refresh":
			refreshed = true
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewClient(config.MediaServerConfig{
		Type:   "jellyfin",
		URL:    srv.URL,
		APIKey: "secret-key",
	})

	info, err := client.TestConnection(context.Background())
	if err != nil || info.ServerName != "MyJellyfin" {
		t.Fatalf("TestConnection failed: err=%v info=%+v", err, info)
	}
	if err := client.RefreshLibrary(context.Background()); err != nil || !refreshed {
		t.Fatalf("RefreshLibrary failed: err=%v refreshed=%v", err, refreshed)
	}
}
