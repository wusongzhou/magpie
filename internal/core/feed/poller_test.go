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
	xml         string
	finalURL    string
	lastCookies map[string]string
}

func (f *fakeRSSClient) Get(_ context.Context, rawURL string, _ map[string]string, cookies map[string]string) (*scraper.HTTPResponse, error) {
	f.lastCookies = cookies
	final := f.finalURL
	if final == "" {
		final = rawURL
	}
	return &scraper.HTTPResponse{
		StatusCode: http.StatusOK,
		Body:       []byte(f.xml),
		FinalURL:   final,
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

const sampleJavDBActorHTML = `<!doctype html><html><body>
<div class="movie-list h cols-4 vcols-8">
  <div class="item">
    <a href="/v/abc123" class="box" title="MIZD-578 Sample Title">
      <div class="video-title"><strong>MIZD-578</strong> Sample Title</div>
    </a>
  </div>
  <div class="item">
    <a href="/v/def456" class="box" title="MIDV-900 Second Title">
      <div class="video-title"><strong>MIDV-900</strong> Second Title</div>
    </a>
  </div>
</div>
</body></html>`

const sampleJavBusStarHTML = `<!doctype html><html><body>
<div id="waterfall">
  <div class="item">
    <a class="movie-box" href="https://www.javbus.com/REBD-1089">
      <div class="photo-frame"><img src="/pics/1.jpg" title="REBD-1089 Tsumugi9" /></div>
      <div class="photo-info"><span>REBD-1089 Tsumugi9<br /><date>REBD-1089</date> / <date>2026-12-31</date></span></div>
    </a>
  </div>
</div>
</body></html>`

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

func TestPollerFetchJavDBActorPage(t *testing.T) {
	tmpDir := t.TempDir()
	gormDB, err := db.Open(filepath.Join(tmpDir, "test.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close(gormDB) })

	f := model.Feed{Name: "石川澪", URL: "https://javdb.com/actors/QV0p9", Enabled: true, AutoScrape: true}
	gormDB.Create(&f)

	var queued []string
	poller := NewPoller(gormDB, func(number string, _ []string, _ bool) (*model.Task, error) {
		queued = append(queued, number)
		return &model.Task{ID: 1}, nil
	})

	client := &fakeRSSClient{xml: sampleJavDBActorHTML}
	cookies := MatchSiteCookies(f.URL, map[string]string{scraper.SiteJavDB: "_jdb_session=xyz"}, nil)
	res1, err := poller.FetchFeedWithCookies(context.Background(), &f, client, cookies)
	if err != nil {
		t.Fatalf("FetchFeedWithCookies(javdb) failed: %v", err)
	}
	if client.lastCookies["_jdb_session"] != "xyz" || client.lastCookies["over18"] != "1" {
		t.Fatalf("expected javdb cookies forwarded, got %+v", client.lastCookies)
	}
	if res1.TotalItems != 2 || res1.NewItems != 2 || res1.QueuedScrape != 2 {
		t.Fatalf("unexpected javdb fetch result: %+v", res1)
	}
	if len(queued) != 2 || queued[0] != "MIZD-578" || queued[1] != "MIDV-900" {
		t.Fatalf("unexpected queued numbers: %+v", queued)
	}

	res2, err := poller.FetchFeedWithCookies(context.Background(), &f, client, cookies)
	if err != nil {
		t.Fatalf("second javdb fetch failed: %v", err)
	}
	if res2.NewItems != 0 || res2.QueuedScrape != 0 {
		t.Fatalf("expected 0 new items on second javdb fetch, got %+v", res2)
	}
}

func TestPollerFetchJavBusStarPage(t *testing.T) {
	tmpDir := t.TempDir()
	gormDB, err := db.Open(filepath.Join(tmpDir, "test.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close(gormDB) })

	f := model.Feed{Name: "明里", URL: "https://www.javbus.com/star/qs6", Enabled: true, AutoScrape: true}
	gormDB.Create(&f)

	var queued []string
	poller := NewPoller(gormDB, func(number string, _ []string, _ bool) (*model.Task, error) {
		queued = append(queued, number)
		return &model.Task{ID: 1}, nil
	})

	client := &fakeRSSClient{xml: sampleJavBusStarHTML}
	cookies := MatchSiteCookies(f.URL, nil, nil)
	res, err := poller.FetchFeedWithCookies(context.Background(), &f, client, cookies)
	if err != nil {
		t.Fatalf("FetchFeedWithCookies(javbus) failed: %v", err)
	}
	if client.lastCookies["existmag"] != "all" {
		t.Fatalf("expected existmag=all default cookie, got %+v", client.lastCookies)
	}
	if res.TotalItems != 1 || res.NewItems != 1 || res.QueuedScrape != 1 {
		t.Fatalf("unexpected javbus fetch result: %+v", res)
	}
	if len(queued) != 1 || queued[0] != "REBD-1089" {
		t.Fatalf("unexpected queued numbers: %+v", queued)
	}
}

func TestMatchSiteCookies(t *testing.T) {
	cookies := MatchSiteCookies(
		"https://my-mirror.example/actors/1",
		map[string]string{scraper.SiteJavDB: "sid=abc"},
		map[string]string{scraper.SiteJavDB: "https://my-mirror.example"},
	)
	if cookies["sid"] != "abc" || cookies["over18"] != "1" {
		t.Fatalf("expected mirror javdb cookies, got %+v", cookies)
	}
	if got := MatchSiteCookies("https://sukebei.nyaa.si/?page=rss", map[string]string{scraper.SiteJavDB: "sid=abc"}, nil); got != nil {
		t.Fatalf("expected nil cookies for non-javdb/javbus feed, got %+v", got)
	}
}
