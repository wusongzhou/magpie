package browsersync

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestFormatMatchingCookies(t *testing.T) {
	now := time.Unix(1800000000, 0)
	cookies := []cdpCookie{
		{Name: "cf_clearance", Value: "token123", Domain: ".javlibrary.com", Expires: float64(now.Add(time.Hour).Unix())},
		{Name: "over18", Value: "18", Domain: "www.javlibrary.com", Expires: -1},
		{Name: "timezone", Value: "-480", Domain: "www.javlibrary.com", Expires: 0},
		{Name: "expired", Value: "old", Domain: ".javlibrary.com", Expires: float64(now.Add(-time.Minute).Unix())},
		{Name: "other", Value: "nope", Domain: ".example.com", Expires: -1},
		{Name: "over18", Value: "18", Domain: ".javlibrary.com", Expires: -1},
	}

	got, count := formatMatchingCookies(cookies, "https://www.javlibrary.com/cn/", now)
	want := "cf_clearance=token123; over18=18; timezone=-480"
	if count != 3 || got != want {
		t.Fatalf("formatMatchingCookies = (%q, %d), want (%q, 3)", got, count, want)
	}
}

func TestFetchSessionFromCDP(t *testing.T) {
	var srv *httptest.Server
	var closed bool

	mux := http.NewServeMux()
	mux.HandleFunc("/json/version", func(w http.ResponseWriter, _ *http.Request) {
		wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
		_ = json.NewEncoder(w).Encode(cdpVersion{
			UserAgent:            "Mozilla/5.0 TestChrome/150.0.0.0 Safari/537.36",
			WebSocketDebuggerURL: wsURL,
		})
	})
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close(websocket.StatusNormalClosure, "")
		for {
			_, data, err := conn.Read(r.Context())
			if err != nil {
				return
			}
			var req struct {
				ID     int    `json:"id"`
				Method string `json:"method"`
			}
			if err := json.Unmarshal(data, &req); err != nil {
				continue
			}
			switch req.Method {
			case "Storage.getCookies":
				// Send an unrelated event first to confirm event skipping works.
				_ = conn.Write(r.Context(), websocket.MessageText, []byte(`{"method":"Inspector.detached","params":{}}`))
				resp := map[string]any{
					"id": req.ID,
					"result": map[string]any{
						"cookies": []cdpCookie{
							{Name: "cf_clearance", Value: "abc", Domain: ".javlibrary.com", Expires: -1},
							{Name: "over18", Value: "18", Domain: "www.javlibrary.com", Expires: -1},
							{Name: "ignore_me", Value: "1", Domain: ".google.com", Expires: -1},
						},
					},
				}
				b, _ := json.Marshal(resp)
				_ = conn.Write(r.Context(), websocket.MessageText, b)
			case "Browser.close":
				closed = true
				return
			}
		}
	})

	srv = httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	res, err := fetchSessionFromCDP(ctx, srv.URL, "https://www.javlibrary.com/", true)
	if err != nil {
		t.Fatalf("fetchSessionFromCDP failed: %v", err)
	}
	if res.UserAgent != "Mozilla/5.0 TestChrome/150.0.0.0 Safari/537.36" {
		t.Fatalf("unexpected UserAgent: %q", res.UserAgent)
	}
	if res.CookieCount != 2 || res.Cookie != "cf_clearance=abc; over18=18" {
		t.Fatalf("unexpected Cookie result: %q (%d)", res.Cookie, res.CookieCount)
	}
	if !closed {
		t.Fatalf("expected Browser.close to be sent")
	}
}
