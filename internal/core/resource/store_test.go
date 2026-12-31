package resource

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"magpie/internal/core/db"
	"magpie/internal/core/scraper"
)

type fakeImageClient struct {
	calls       int
	lastReferer string
	payload     []byte
}

func (f *fakeImageClient) Get(_ context.Context, rawURL string, headers map[string]string, _ map[string]string) (*scraper.HTTPResponse, error) {
	f.calls++
	f.lastReferer = headers["Referer"]
	return &scraper.HTTPResponse{
		StatusCode: http.StatusOK,
		Body:       f.payload,
		FinalURL:   rawURL,
	}, nil
}

func (f *fakeImageClient) PostForm(_ context.Context, rawURL string, _ map[string]string, _ map[string]string, _ map[string]string) (*scraper.HTTPResponse, error) {
	return &scraper.HTTPResponse{StatusCode: http.StatusNotFound, FinalURL: rawURL}, nil
}

func (f *fakeImageClient) PostJSON(_ context.Context, rawURL string, _ any, _ map[string]string, _ map[string]string) (*scraper.HTTPResponse, error) {
	return &scraper.HTTPResponse{StatusCode: http.StatusNotFound, FinalURL: rawURL}, nil
}

func TestAssetHandlerSecurityAndRouting(t *testing.T) {
	tmpDir := t.TempDir()
	store, err := NewStore(tmpDir, nil)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}

	sampleFile := filepath.Join(store.BaseDir(), "poster.txt")
	if err := os.WriteFile(sampleFile, []byte("hello-poster"), 0o644); err != nil {
		t.Fatalf("write sample file: %v", err)
	}

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("next:" + r.URL.Path))
	})
	handler := NewAssetHandler(next, store)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/resources/poster.txt", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "hello-poster" {
		t.Fatalf("expected 200 hello-poster, got %d %q", rec.Code, rec.Body.String())
	}

	for _, bad := range []string{"/resources/../secret.txt", "/resources/a/../../secret.txt", "/resources/"} {
		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, bad, nil))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("path %q: expected 400, got %d", bad, rec.Code)
		}
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/resources/missing.jpg", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/index.html", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "next:/index.html" {
		t.Fatalf("expected delegation to next, got %d %q", rec.Code, rec.Body.String())
	}
}

func TestDownloadCacheAndLookup(t *testing.T) {
	tmpDir := t.TempDir()
	gormDB, err := db.Open(filepath.Join(tmpDir, "test.db"))
	if err != nil {
		t.Fatalf("db.Open failed: %v", err)
	}
	t.Cleanup(func() { _ = db.Close(gormDB) })

	store, err := NewStore(tmpDir, gormDB)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}

	// Minimal valid PNG signature header bytes.
	pngBytes := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}
	client := &fakeImageClient{payload: pngBytes}
	targetURL := "https://www.javbus.com/pics/thumb/8abc.jpg"

	res1, err := store.Download(context.Background(), client, targetURL, "https://www.javbus.com/")
	if err != nil {
		t.Fatalf("Download failed: %v", err)
	}
	if client.calls != 1 || client.lastReferer != "https://www.javbus.com/" {
		t.Fatalf("unexpected client call: calls=%d referer=%q", client.calls, client.lastReferer)
	}
	if res1.MimeType != "image/png" || res1.LocalPath == "" {
		t.Fatalf("unexpected resource: %+v", res1)
	}

	// Second call hits local cache without another HTTP request.
	res2, err := store.Download(context.Background(), client, targetURL, "https://www.javbus.com/")
	if err != nil {
		t.Fatalf("cached Download failed: %v", err)
	}
	if client.calls != 1 || res2.SHA256 != res1.SHA256 {
		t.Fatalf("expected cache hit (calls=1), got calls=%d", client.calls)
	}

	lookup := store.LookupLocalURLs([]string{targetURL})
	if got := FirstLocalURL([]string{targetURL}, lookup); got != "/resources/"+res1.LocalPath {
		t.Fatalf("unexpected local url: %q", got)
	}
}
