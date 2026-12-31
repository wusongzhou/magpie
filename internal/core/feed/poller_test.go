package feed

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"

	"magpie/internal/core/db"
	"magpie/internal/core/scraper"
	"magpie/internal/model"
)

type fakeRSSClient struct {
	xml string
}

func (f *fakeRSSClient) Get(_ context.Context, rawURL string, _ map[string]string, _ map[string]string) (*scraper.HTTPResponse, error) {
	return &scraper.HTTPResponse{
		StatusCode: http.StatusOK,
		Body:       []byte(f.xml),
		FinalURL:   rawURL,
	}, nil
}

func (f *fakeRSSClient) PostForm(_ context.Context, rawURL string, _ map[string]string, _ map[string]string, _ map[string]string) (*scraper.HTTPResponse, error) {
	return &scraper.HTTPResponse{StatusCode: http.StatusNotFound, FinalURL: rawURL}, nil
}

func (f *fakeRSSClient) PostJSON(_ context.Context, rawURL string, _ any, _ map[string]string, _ map[string]string) (*scraper.HTTPResponse, error) {
	return &scraper.HTTPResponse{StatusCode: http.StatusNotFound, FinalURL: rawURL}, nil
}

const sampleRSS = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><title>Releases</title>
  <item><guid>1</guid><title>[New] SSIS-001 Sample Release</title><link>https://example.com/1</link></item>
  <item><guid>2</guid><title>ABP-999 Another Release</title><link>https://example.com/2</link></item>
  <item><guid>3</guid><title>Announcement without code</title><link>https://example.com/3</link></item>
</channel></rss>`

func TestPollerFetchDedupAndAutoScrape(t *testing.T) {
	tmpDir := t.TempDir()
	gormDB, err := db.Open(filepath.Join(tmpDir, "test.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close(gormDB) })

	// Seed SSIS-001 as already in library -> should NOT be re-queued!
	gormDB.Create(&model.Metadata{Number: "SSIS-001", Title: "Existing"})

	f := model.Feed{Name: "Test", URL: "https://example.com/rss.xml", Enabled: true, AutoScrape: true}
	gormDB.Create(&f)

	var queued []string
	poller := NewPoller(gormDB, func(number string, _ []string, _ bool) (*model.Task, error) {
		queued = append(queued, number)
		return &model.Task{ID: 1}, nil
	})

	res1, err := poller.FetchFeed(context.Background(), &f, &fakeRSSClient{xml: sampleRSS})
	if err != nil {
		t.Fatalf("FetchFeed failed: %v", err)
	}
	if res1.TotalItems != 3 || res1.NewItems != 3 || res1.QueuedScrape != 1 {
		t.Fatalf("unexpected first fetch result: %+v", res1)
	}
	if len(queued) != 1 || queued[0] != "ABP-999" {
		t.Fatalf("expected only ABP-999 queued, got %+v", queued)
	}

	// Second fetch deduplicates all 3 items.
	res2, err := poller.FetchFeed(context.Background(), &f, &fakeRSSClient{xml: sampleRSS})
	if err != nil {
		t.Fatalf("second FetchFeed failed: %v", err)
	}
	if res2.NewItems != 0 || res2.QueuedScrape != 0 {
		t.Fatalf("expected 0 new items on second fetch, got %+v", res2)
	}
}
