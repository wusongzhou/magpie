package task

import (
	"context"
	"net/http"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"magpie/internal/core/config"
	"magpie/internal/core/db"
	"magpie/internal/core/resource"
	"magpie/internal/core/scraper"
	"magpie/internal/core/scraper/sites"
	"magpie/internal/model"
)

type stubHTTPClient struct {
	responses map[string]*scraper.HTTPResponse
}

func (s *stubHTTPClient) Get(_ context.Context, rawURL string, _ map[string]string, _ map[string]string) (*scraper.HTTPResponse, error) {
	if r, ok := s.responses[rawURL]; ok {
		return r, nil
	}
	return &scraper.HTTPResponse{StatusCode: http.StatusNotFound, FinalURL: rawURL}, nil
}

func (s *stubHTTPClient) PostForm(_ context.Context, rawURL string, _ map[string]string, _ map[string]string, _ map[string]string) (*scraper.HTTPResponse, error) {
	if r, ok := s.responses[rawURL]; ok {
		return r, nil
	}
	return &scraper.HTTPResponse{StatusCode: http.StatusNotFound, FinalURL: rawURL}, nil
}

func (s *stubHTTPClient) PostJSON(_ context.Context, rawURL string, _ any, _ map[string]string, _ map[string]string) (*scraper.HTTPResponse, error) {
	if r, ok := s.responses[rawURL]; ok {
		return r, nil
	}
	return &scraper.HTTPResponse{StatusCode: http.StatusNotFound, FinalURL: rawURL}, nil
}

func TestManagerScrapeEndToEnd(t *testing.T) {
	tmpDir := t.TempDir()
	gormDB, err := db.Open(filepath.Join(tmpDir, "magpie.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close(gormDB) })

	resStore, err := resource.NewStore(tmpDir, gormDB)
	if err != nil {
		t.Fatalf("resource.NewStore: %v", err)
	}

	pngBytes := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 1, 2, 3, 4}
	mockClient := &stubHTTPClient{
		responses: map[string]*scraper.HTTPResponse{
			"https://javdb.com/search?q=SSIS-001&locale=zh": {
				StatusCode: 200,
				Body:       []byte(`<html><body><a class="box" href="/v/xyz"><div class="video-title"><strong>SSIS-001</strong> 中文片名</div></a></body></html>`),
			},
			"https://javdb.com/v/xyz": {
				StatusCode: 200,
				Body: []byte(`<html><body>
					<h2 class="title"><strong class="current-title">中文片名</strong></h2>
					<a class="copy-to-clipboard" data-clipboard-text="SSIS-001"></a>
					<img class="video-cover" src="https://c0.jdbstatic.com/cover.png" />
					<div class="panel-block"><strong>評分:</strong><span class="value"><span class="score-stars">★★★★</span> 4.5分</span></div>
				</body></html>`),
			},
			"https://www.javbus.com/SSIS-001": {
				StatusCode: 200,
				Body: []byte(`<html><body>
					<h3>SSIS-001 Bus Title</h3>
					<a class="bigImage" href="/pics/cover/8abc_b.jpg"></a>
					<p><span class="header">識別碼:</span> <span>SSIS-001</span></p>
					<p><span class="header">發行日期:</span> 2024-03-15</p>
					<p><span class="header">長度:</span> 120分鐘</p>
					<p><a href="/studio/1">S1</a></p>
				</body></html>`),
			},
			"https://www.javbus.com/pics/thumb/8abc.jpg": {StatusCode: 200, Body: pngBytes},
			"https://c0.jdbstatic.com/cover.png":         {StatusCode: 200, Body: pngBytes},
		},
	}

	var mu sync.Mutex
	var updatedMetaID uint
	doneCh := make(chan struct{}, 1)

	cfg := config.DefaultConfig()
	mgr := NewManager(
		gormDB,
		scraper.NewRegistry(sites.All()...),
		resStore,
		func() config.Config { return cfg },
		func(_ string, _ int) (scraper.HTTPClient, error) { return mockClient, nil },
		func(eventName string, payload any) {
			if eventName == "metadata:updated" {
				mu.Lock()
				if id, ok := payload.(uint); ok {
					updatedMetaID = id
				}
				mu.Unlock()
				select {
				case doneCh <- struct{}{}:
				default:
				}
			}
		},
	)

	ctx, cancel := context.WithCancel(context.Background())
	mgr.Start(ctx)
	t.Cleanup(func() {
		cancel()
		mgr.Wait()
	})

	enqueued, err := mgr.EnqueueScrape("ssis-001", nil, false)
	if err != nil {
		t.Fatalf("EnqueueScrape: %v", err)
	}

	select {
	case <-doneCh:
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for scrape task to finish")
	}

	var finished model.Task
	if err := gormDB.First(&finished, enqueued.ID).Error; err != nil {
		t.Fatalf("query task: %v", err)
	}
	if finished.Status != StatusSucceeded {
		t.Fatalf("expected succeeded task, got status=%s err=%s", finished.Status, finished.Error)
	}

	mu.Lock()
	metaID := updatedMetaID
	mu.Unlock()

	var meta model.Metadata
	if err := gormDB.First(&meta, metaID).Error; err != nil {
		t.Fatalf("query metadata: %v", err)
	}
	if meta.Title != "中文片名" || meta.Studio != "S1" || meta.Runtime != 120 || meta.Scores["javdb"] != 9.0 {
		t.Fatalf("unexpected merged metadata: %+v", meta)
	}

	var resCount int64
	gormDB.Model(&model.Resource{}).Count(&resCount)
	if resCount < 2 {
		t.Fatalf("expected poster and thumb downloaded into resources, got %d", resCount)
	}
}

func TestEnqueueScrapeInFlightDedup(t *testing.T) {
	tmpDir := t.TempDir()
	gormDB, err := db.Open(filepath.Join(tmpDir, "dedup.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close(gormDB) })

	mgr := NewManager(gormDB, scraper.NewRegistry(sites.All()...), nil, func() config.Config {
		return config.DefaultConfig()
	}, nil, nil)

	t1, err := mgr.EnqueueScrape("SSIS-001", nil, false)
	if err != nil {
		t.Fatalf("first enqueue: %v", err)
	}
	t2, err := mgr.EnqueueScrape("ssis-001", nil, false)
	if err != nil {
		t.Fatalf("second enqueue: %v", err)
	}
	if t1.ID != t2.ID {
		t.Fatalf("expected in-flight duplicate scrape to coalesce to task #%d, got #%d", t1.ID, t2.ID)
	}
}
