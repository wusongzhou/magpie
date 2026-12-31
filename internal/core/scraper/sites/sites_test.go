package sites

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"magpie/internal/core/scraper"
)

type mockHTTPClient struct {
	responses     map[string]*scraper.HTTPResponse
	postResponses map[string]*scraper.HTTPResponse
	jsonResponses map[string]*scraper.HTTPResponse
}

func (m *mockHTTPClient) Get(_ context.Context, rawURL string, _ map[string]string, _ map[string]string) (*scraper.HTTPResponse, error) {
	if resp, ok := m.responses[rawURL]; ok {
		return resp, nil
	}
	return &scraper.HTTPResponse{StatusCode: http.StatusNotFound, FinalURL: rawURL}, nil
}

func (m *mockHTTPClient) PostForm(_ context.Context, rawURL string, data map[string]string, _ map[string]string, _ map[string]string) (*scraper.HTTPResponse, error) {
	key := rawURL + "|sn=" + data["sn"]
	if resp, ok := m.postResponses[key]; ok {
		return resp, nil
	}
	return &scraper.HTTPResponse{StatusCode: http.StatusNotFound, FinalURL: rawURL}, nil
}

func (m *mockHTTPClient) PostJSON(_ context.Context, rawURL string, _ any, _ map[string]string, _ map[string]string) (*scraper.HTTPResponse, error) {
	if resp, ok := m.jsonResponses[rawURL]; ok {
		return resp, nil
	}
	return &scraper.HTTPResponse{StatusCode: http.StatusNotFound, FinalURL: rawURL}, nil
}

const javBusDetailHTML = `
<html><body>
<h3>SSIS-001 Sample JavBus Title</h3>
<div class="movie">
  <a class="bigImage" href="/pics/cover/8abc_b.jpg"><img src="/pics/cover/8abc_b.jpg"/></a>
  <div class="info">
    <p><span class="header">識別碼:</span> <span>SSIS-001</span></p>
    <p><span class="header">發行日期:</span> 2024-03-15</p>
    <p><span class="header">長度:</span> 120分鐘</p>
    <p><span class="header">導演:</span> <a href="/director/d1">Director Bus</a></p>
    <p><span class="header">製作商:</span> <a href="/studio/s1">S1 NO.1 STYLE</a></p>
    <p><span class="header">發行商:</span> <a href="/label/l1">S1 Label</a></p>
    <p><span class="header">系列:</span> <a href="/series/se1">Best Series</a></p>
    <p>
      <span class="genre"><label><a href="/genre/g1">HD</a></label></span>
      <span class="genre"><label><a href="/genre/g2">Drama</a></label></span>
    </p>
    <div class="star-name"><a href="/star/a1">Actor One</a></div>
    <div class="star-name"><a href="/star/a2">Actor Two</a></div>
  </div>
</div>
<div id="sample-waterfall">
  <a href="https://pics.dmm.co.jp/sample1.jpg"></a>
  <a href="/pics/sample/s2.jpg"></a>
</div>
</body></html>
`

const javBusSearchHTML = `
<html><body>
<a class="movie-box" href="https://www.javbus.com/SSIS-002">
  <div class="photo-info"><span>Other</span><date>SSIS-002</date><date>2024-01-01</date></div>
</a>
<a class="movie-box" href="https://www.javbus.com/JAC-079">
  <div class="photo-info"><span>Match</span><date>JAC-079</date><date>2024-03-15</date></div>
</a>
</body></html>
`

func TestJavBusPosterDerivation(t *testing.T) {
	if got := PosterURLFor("https://www.javbus.com", "/pics/cover/8abc_b.jpg"); got != "https://www.javbus.com/pics/thumb/8abc.jpg" {
		t.Fatalf("unexpected censored poster URL: %q", got)
	}
	if got := PosterURLFor("https://www.javbus.com", "/imgs/cover/9xyz_b.jpg"); got != "https://www.javbus.com/imgs/thumbs/9xyz.jpg" {
		t.Fatalf("unexpected uncensored poster URL: %q", got)
	}
	if got := PosterURLFor("https://www.javbus.com", "/other/cover/9xyz.jpg"); got != "" {
		t.Fatalf("expected empty for unknown root, got %q", got)
	}
}

func TestJavBusFetchDirectAndSearchFallback(t *testing.T) {
	site := NewJavBusSite()
	client := &mockHTTPClient{
		responses: map[string]*scraper.HTTPResponse{
			"https://www.javbus.com/SSIS-001":                          {StatusCode: 200, Body: []byte(javBusDetailHTML)},
			"https://www.javbus.com/search/390JAC-079&type=&parent=ce": {StatusCode: 200, Body: []byte(javBusSearchHTML)},
			"https://www.javbus.com/JAC-079":                           {StatusCode: 200, Body: []byte(javBusDetailHTML)},
		},
	}

	meta, err := site.Fetch(context.Background(), client, "SSIS-001", scraper.FetchOptions{})
	if err != nil {
		t.Fatalf("direct fetch failed: %v", err)
	}
	if meta.Number != "SSIS-001" || meta.Runtime != 120 || meta.ReleaseDate != "2024-03-15" {
		t.Fatalf("unexpected core fields: %+v", meta)
	}
	if meta.Studio != "S1 NO.1 STYLE" || meta.Director != "Director Bus" || len(meta.Actors) != 2 || len(meta.Tags) != 2 {
		t.Fatalf("unexpected parsed fields: %+v", meta)
	}
	if len(meta.PosterURLs) != 1 || meta.PosterURLs[0] != "https://www.javbus.com/pics/thumb/8abc.jpg" {
		t.Fatalf("unexpected poster urls: %+v", meta.PosterURLs)
	}
	if len(meta.Extrafanart) != 2 {
		t.Fatalf("unexpected extrafanart: %+v", meta.Extrafanart)
	}

	// Search fallback for amateur variant 390JAC-079 -> JAC-079.
	meta2, err := site.Fetch(context.Background(), client, "390JAC-079", scraper.FetchOptions{})
	if err != nil || meta2 == nil {
		t.Fatalf("search fallback failed: err=%v meta=%+v", err, meta2)
	}

	// Miss returns ErrNotFound.
	_, err = site.Fetch(context.Background(), client, "UNKNOWN-999", scraper.FetchOptions{})
	if !errors.Is(err, scraper.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

const javDBSearchHTML = `
<html><body>
<div class="modal"><form class="auth-view"><input type="password"/></form></div>
<a class="box" href="/v/abc123">
  <div class="video-title"><strong>SSIS-001</strong> 中文标题测试</div>
</a>
</body></html>
`

const javDBDetailHTML = `
<html><body>
<h2 class="title is-4"><strong class="current-title">中文标题测试</strong></h2>
<a class="button is-white copy-to-clipboard" data-clipboard-text="SSIS-001">Copy</a>
<img class="video-cover" src="https://c0.jdbstatic.com/covers/ab/abc123.jpg" />
<nav class="panel">
  <div class="panel-block"><strong>日期:</strong><span class="value">2024-03-14</span></div>
  <div class="panel-block"><strong>時長:</strong><span class="value">120 分鍾</span></div>
  <div class="panel-block"><strong>導演:</strong><span class="value"><a href="/d/1">Director DB</a></span></div>
  <div class="panel-block"><strong>片商:</strong><span class="value"><a href="/m/1">S1</a></span></div>
  <div class="panel-block"><strong>發行:</strong><span class="value"><a href="/p/1">S1 Pub</a></span></div>
  <div class="panel-block"><strong>系列:</strong><span class="value"><a href="/s/1">Series DB</a></span></div>
  <div class="panel-block"><strong>評分:</strong><span class="value"><span class="score-stars">★★★★</span> 4.25分, 由120人評價</span></div>
  <div class="panel-block"><strong>類別:</strong><span class="value"><a href="/t/1">單體作品</a><a href="/t/2">高清</a></span></div>
  <div class="panel-block"><strong>演員:</strong><span class="value"><a class="actor-female" href="/a/1">女优甲</a><a class="symbol-name" href="/a/1">女优甲別名</a><a href="/a/2">男优乙</a></span></div>
</nav>
<div class="tile-images preview-images">
  <a class="tile-item" href="https://c0.jdbstatic.com/samples/1.jpg"></a>
</div>
<video id="preview-video"><source src="https://cdn.example.com/preview.mp4" /></video>
</body></html>
`

const javDBLoginPageHTML = `
<html><body>
<div class="container">
  <form class="auth-view"><input type="password" name="password"/></form>
</div>
</body></html>
`

func TestJavDBFetchAndLoginRejection(t *testing.T) {
	site := NewJavDBSite()
	client := &mockHTTPClient{
		responses: map[string]*scraper.HTTPResponse{
			"https://javdb.com/search?q=SSIS-001&locale=zh": {StatusCode: 200, Body: []byte(javDBSearchHTML)},
			"https://javdb.com/v/abc123":                    {StatusCode: 200, Body: []byte(javDBDetailHTML)},
			"https://javdb.com/search?q=LOCK-001&locale=zh": {StatusCode: 200, Body: []byte(javDBLoginPageHTML)},
		},
	}

	meta, err := site.Fetch(context.Background(), client, "SSIS-001", scraper.FetchOptions{})
	if err != nil {
		t.Fatalf("javdb fetch failed: %v", err)
	}
	if meta.Title != "中文标题测试" || meta.Number != "SSIS-001" || meta.Runtime != 120 {
		t.Fatalf("unexpected javdb fields: %+v", meta)
	}
	if len(meta.Actors) != 2 || meta.Actors[0].Gender != "female" || meta.Actors[1].Gender != "male" {
		t.Fatalf("unexpected javdb actors: %+v", meta.Actors)
	}
	if meta.Score == nil || *meta.Score != 4.25 || meta.ScoreMax != 5.0 {
		t.Fatalf("unexpected javdb score: %+v", meta.Score)
	}
	if len(meta.TrailerURLs) != 1 || len(meta.Extrafanart) != 1 {
		t.Fatalf("unexpected javdb media: trailers=%+v stills=%+v", meta.TrailerURLs, meta.Extrafanart)
	}

	// Full-page login form triggers ErrLoginRequired (while modal login form in javDBSearchHTML did not!).
	_, err = site.Fetch(context.Background(), client, "LOCK-001", scraper.FetchOptions{})
	if !errors.Is(err, scraper.ErrLoginRequired) {
		t.Fatalf("expected ErrLoginRequired, got %v", err)
	}
}

const jav321DetailHTML = `
<html><body>
<div class="panel-heading"><h3>FANZA Sample Title</h3></div>
<div class="panel-body">
  <img src="https://pics.dmm.co.jp//digital/video/ssis00001/ssis00001ps.jpg" />
  <div class="col-md-9">
    <b>出演者</b>: <a href="/star/1">Actor 321</a><br/>
    <b>ジャンル</b>: <a href="/genre/1">単体作品</a> <a href="/genre/2">4K</a><br/>
    <b>品番</b>: SSIS-001<br/>
    <b>配信開始日</b>: 2024-03-15<br/>
    <b>収録時間</b>: 120 minutes<br/>
    <b>メーカー</b>: <a href="/company/1">S1 NO.1 STYLE</a><br/>
    <b>シリーズ</b>: <a href="/series/1">Best Series</a><br/>
  </div>
  <div class="row"><div class="col-md-12">这是一段来自 FANZA 的完整剧情简介。</div></div>
</div>
<a href="/snapshot/1"><img src="https://pics.dmm.co.jp//digital/video/ssis00001/ssis00001pl.jpg" /></a>
<a href="/snapshot/2"><img src="https://pics.dmm.co.jp/digital/video/ssis00001/ssis00001jp-1.jpg" /></a>
<ul class="dropdown-menu"><li><a href="/video/ssis00001">Link</a></li></ul>
</body></html>
`

func TestJav321FetchWithPlot(t *testing.T) {
	site := NewJav321Site()
	client := &mockHTTPClient{
		postResponses: map[string]*scraper.HTTPResponse{
			"https://www.jav321.com/search|sn=SSIS-001": {
				StatusCode: 200,
				Body:       []byte(jav321DetailHTML),
				FinalURL:   "https://www.jav321.com/video/ssis00001",
			},
		},
	}

	meta, err := site.Fetch(context.Background(), client, "SSIS-001", scraper.FetchOptions{})
	if err != nil {
		t.Fatalf("jav321 fetch failed: %v", err)
	}
	if meta.Title != "FANZA Sample Title" || meta.Plot != "这是一段来自 FANZA 的完整剧情简介。" {
		t.Fatalf("unexpected jav321 title/plot: %+v", meta)
	}
	if meta.Studio != "S1 NO.1 STYLE" || meta.Runtime != 120 || len(meta.Actors) != 1 || len(meta.Tags) != 2 {
		t.Fatalf("unexpected jav321 fields: %+v", meta)
	}
	if len(meta.PosterURLs) != 1 || meta.PosterURLs[0] != "https://pics.dmm.co.jp/digital/video/ssis00001/ssis00001ps.jpg" {
		t.Fatalf("unexpected cleaned poster url: %+v", meta.PosterURLs)
	}
	if len(meta.ThumbURLs) != 1 || len(meta.Extrafanart) != 1 {
		t.Fatalf("unexpected thumb/extrafanart: thumbs=%+v stills=%+v", meta.ThumbURLs, meta.Extrafanart)
	}
}
