package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		cur  string
		lat  string
		want int
	}{
		{"0.1.0", "v0.1.0", 0},
		{"v0.1.0", "v0.2.0", -1},
		{"v0.10.0", "v0.2.0", 1},
		{"v0.2.0-beta.1", "v0.2.0", -1},
		{"v0.2.0", "v0.2.0-beta.1", 1},
		{"1.2.3", "1.2.4", -1},
	}
	for _, tc := range cases {
		if got := CompareVersions(tc.cur, tc.lat); got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.cur, tc.lat, got, tc.want)
		}
	}
}

func TestCheckManifestAndDownloadVerify(t *testing.T) {
	payload := []byte("fake-msi-installer-content")
	sum := sha256.Sum256(payload)
	hexSum := hex.EncodeToString(sum[:])

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest.json":
			_ = json.NewEncoder(w).Encode(Manifest{
				Version:     "v0.2.0",
				PublishedAt: "2026-12-31T12:00:00Z",
				Notes:       "新增 WebDAV/SMB 支持",
				ReleaseURL:  srv.URL + "/releases/v0.2.0",
				Assets: map[string]Asset{
					"windows-amd64-msi": {
						Name:   "magpie-v0.2.0-windows-amd64.msi",
						URL:    srv.URL + "/magpie.msi",
						SHA256: hexSum,
						Size:   int64(len(payload)),
					},
					"android-arm64-apk": {
						Name:   "magpie-v0.2.0-android-arm64-v8a.apk",
						URL:    srv.URL + "/magpie.apk",
						SHA256: hexSum,
						Size:   int64(len(payload)),
					},
				},
			})
		case "/magpie.msi":
			_, _ = w.Write(payload)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	// Windows check.
	winRes, err := Check(context.Background(), "v0.1.0", Options{
		ManifestURL: srv.URL + "/latest.json",
		GOOS:        "windows",
		GOARCH:      "amd64",
		IsPortable:  false,
		Client:      srv.Client(),
	})
	if err != nil {
		t.Fatalf("Check windows: %v", err)
	}
	if !winRes.HasUpdate || winRes.AssetKey != "windows-amd64-msi" {
		t.Fatalf("unexpected windows check result: %+v", winRes)
	}

	// Android arm64 check.
	andRes, err := Check(context.Background(), "v0.1.0", Options{
		ManifestURL: srv.URL + "/latest.json",
		GOOS:        "android",
		GOARCH:      "arm64",
		Client:      srv.Client(),
	})
	if err != nil {
		t.Fatalf("Check android: %v", err)
	}
	if !andRes.HasUpdate || andRes.AssetKey != "android-arm64-apk" {
		t.Fatalf("unexpected android check result: %+v", andRes)
	}

	// Download + SHA256 verify.
	dest := t.TempDir()
	path, err := Download(context.Background(), winRes.DownloadURL, winRes.SHA256, dest, winRes.AssetName, "", srv.Client(), nil)
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != string(payload) {
		t.Fatalf("downloaded content mismatch: err=%v", err)
	}

	// Corrupted SHA256 must fail and clean up.
	if _, err := Download(context.Background(), winRes.DownloadURL, "0000deadbeef", dest, "bad.msi", "", srv.Client(), nil); err == nil {
		t.Fatalf("expected SHA256 verification error")
	}
}

func TestCheckFallbackToGitHubAPI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/latest.json" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{
			"tag_name": "v0.3.0",
			"body": "API fallback notes",
			"html_url": "https://github.com/wusongzhou/magpie/releases/tag/v0.3.0",
			"published_at": "2026-12-31T12:00:00Z",
			"assets": [
				{"name": "magpie-v0.3.0-windows-amd64.msi", "size": 1234, "browser_download_url": "https://example.com/app.msi"}
			]
		}`))
	}))
	defer srv.Close()

	res, err := Check(context.Background(), "0.1.0", Options{
		ManifestURL:   srv.URL + "/latest.json",
		ReleaseAPIURL: srv.URL + "/api/latest",
		GOOS:          "windows",
		GOARCH:        "amd64",
		Client:        srv.Client(),
	})
	if err != nil {
		t.Fatalf("Check fallback: %v", err)
	}
	if !res.HasUpdate || res.LatestVersion != "v0.3.0" || res.AssetKey != "windows-amd64-msi" {
		t.Fatalf("unexpected fallback result: %+v", res)
	}
}

func TestCheckFallbackToReleasesList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest.json", "/repos/wusongzhou/magpie/releases/latest":
			w.WriteHeader(http.StatusNotFound)
		case "/repos/wusongzhou/magpie/releases":
			if r.URL.RawQuery != "per_page=5" {
				t.Errorf("unexpected query: %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`[
				{"tag_name": "v0.5.0-draft", "draft": true, "assets": []},
				{"tag_name": "v0.4.0-beta.1", "draft": false, "body": "prerelease", "html_url": "https://example.com/r/v0.4.0-beta.1", "assets": [
					{"name": "magpie-v0.4.0-beta.1-windows-amd64.msi", "size": 2048, "browser_download_url": "https://example.com/app-beta.msi"}
				]}
			]`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	res, err := Check(context.Background(), "v0.1.0", Options{
		ManifestURL:   srv.URL + "/latest.json",
		ReleaseAPIURL: srv.URL + "/repos/wusongzhou/magpie/releases/latest",
		GOOS:          "windows",
		GOARCH:        "amd64",
		Client:        srv.Client(),
	})
	if err != nil {
		t.Fatalf("Check releases list fallback: %v", err)
	}
	if !res.HasUpdate || res.LatestVersion != "v0.4.0-beta.1" || res.AssetKey != "windows-amd64-msi" {
		t.Fatalf("unexpected result: %+v", res)
	}
}

func TestCheckNotFoundReturnsFriendlyError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	_, err := Check(context.Background(), "v0.1.0", Options{
		ManifestURL:   srv.URL + "/latest.json",
		ReleaseAPIURL: srv.URL + "/repos/wusongzhou/magpie/releases/latest",
		Client:        srv.Client(),
	})
	if err == nil {
		t.Fatalf("expected error when all endpoints return 404")
	}
	if !strings.Contains(err.Error(), "未找到公开的发布版本") {
		t.Fatalf("expected friendly 404 error, got: %v", err)
	}
}

func TestCheckGitHubTokenHeader(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/latest.json" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		gotAuth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"tag_name": "v0.2.0", "assets": []}`))
	}))
	defer srv.Close()

	_, err := Check(context.Background(), "v0.1.0", Options{
		ManifestURL:   srv.URL + "/latest.json",
		ReleaseAPIURL: srv.URL + "/repos/wusongzhou/magpie/releases/latest",
		GitHubToken:   "test-token",
		Client:        srv.Client(),
	})
	if err != nil {
		t.Fatalf("Check with token: %v", err)
	}
	if gotAuth != "Bearer test-token" {
		t.Fatalf("expected Authorization 'Bearer test-token', got %q", gotAuth)
	}
}
