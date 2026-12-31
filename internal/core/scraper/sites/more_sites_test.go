package sites

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/transform"

	"magpie/internal/core/scraper"
)

func encodeEUCJP(t *testing.T, s string) []byte {
	t.Helper()
	b, _, err := transform.Bytes(japanese.EUCJP.NewEncoder(), []byte(s))
	if err != nil {
		t.Fatalf("encode EUC-JP: %v", err)
	}
	return b
}

func TestAllRegistryCount(t *testing.T) {
	all := All()
	if len(all) != 26 {
		t.Fatalf("expected 26 built-in sites, got %d", len(all))
	}
	seen := map[string]bool{}
	for _, s := range all {
		if seen[s.Name()] {
			t.Fatalf("duplicate site name: %s", s.Name())
		}
		seen[s.Name()] = true
	}
}

func TestDMMSiteDigitalGraphQL(t *testing.T) {
	client := &mockHTTPClient{
		responses: map[string]*scraper.HTTPResponse{
			"https://www.dmm.co.jp/search/=/searchstr=ssis00001/sort=ranking/": {
				StatusCode: http.StatusOK,
				Body:       []byte(`<script>{"detailUrl":"https://video.dmm.co.jp/av/content/?id=ssis00001"}</script>`),
			},
		},
		jsonResponses: map[string]*scraper.HTTPResponse{
			"https://api.video.dmm.co.jp/graphql": {
				StatusCode: http.StatusOK,
				Body: []byte(`{
					"data": {
						"ppvContent": {
							"title": "DMM Digital Title",
							"description": "DMM Plot",
							"deliveryStartDate": "2024-03-14T15:00:00Z",
							"duration": 7200,
							"actresses": [{"name": "Actress A"}],
							"directors": [{"name": "Director D"}],
							"series": {"name": "Series S"},
							"maker": {"name": "S1"},
							"label": {"name": "S1 Label"},
							"genres": [{"name": "HD"}],
							"packageImage": {"largeUrl": "https://pics.dmm.co.jp/digital/video/ssis00001/ssis00001pl.jpg", "mediumUrl": "https://pics.dmm.co.jp/digital/video/ssis00001/ssis00001ps.jpg"},
							"sampleImages": [{"imageUrl": "https://pics.dmm.co.jp/digital/video/ssis00001/ssis00001-1.jpg", "largeImageUrl": ""}],
							"sample2DMovie": {"highestMovieUrl": "https://cc3001.dmm.co.jp/litevideo/freepv/s/ssi/ssis00001/ssis00001_mhb_w.mp4"}
						},
						"reviewSummary": {"average": 4.6}
					}
				}`),
			},
		},
	}

	rm, err := NewDMMSite().Fetch(context.Background(), client, "SSIS-001", scraper.FetchOptions{})
	if err != nil {
		t.Fatalf("DMM fetch failed: %v", err)
	}
	if rm.Number != "SSIS-1" || rm.Title != "DMM Digital Title" || rm.Runtime != 120 {
		t.Fatalf("unexpected DMM metadata: %+v", rm)
	}
	if rm.ReleaseDate != "2024-03-15" {
		t.Fatalf("expected JST release date 2024-03-15, got %q", rm.ReleaseDate)
	}
	if len(rm.Extrafanart) != 1 || rm.Extrafanart[0] != "https://pics.dmm.co.jp/digital/video/ssis00001/ssis00001jp-1.jpg" {
		t.Fatalf("unexpected DMM extrafanart: %v", rm.Extrafanart)
	}
	if rm.Score == nil || *rm.Score != 4.6 {
		t.Fatalf("unexpected DMM score: %v", rm.Score)
	}
}

func TestMGStageSite(t *testing.T) {
	detailHTML := `<html><body>
		<div id="center_column"><div><h1>300MIUM-123 Sample Title</h1></div></div>
		<table>
			<tr><th>出演</th><td><a href="/a">Fake Amateur Name 22</a></td></tr>
			<tr><th>メーカー</th><td><a href="/m">MGS Maker</a></td></tr>
			<tr><th>収録時間</th><td>95min</td></tr>
			<tr><th>配信開始日</th><td>2024/05/01</td></tr>
			<tr><th>ジャンル</th><td><a href="/g1">素人</a><a href="/g2">ナンパ</a></td></tr>
		</table>
		<a id="EnlargeImage" href="https://image.mgstage.com/images/mgs/300mium/123/pb_e_300mium-123.jpg"></a>
		<dl id="sample-photo"><ul><li><a href="https://image.mgstage.com/s1.jpg"></a></li></ul></dl>
		<dl id="introduction"><dd><p>Great intro line</p><p class="more">すべてを見る</p></dd></dl>
	</body></html>`

	client := &mockHTTPClient{
		responses: map[string]*scraper.HTTPResponse{
			"https://www.mgstage.com/product/product_detail/300MIUM-123/": {
				StatusCode: http.StatusOK,
				Body:       []byte(detailHTML),
			},
		},
	}

	rm, err := NewMGStageSite().Fetch(context.Background(), client, "300MIUM-123", scraper.FetchOptions{})
	if err != nil {
		t.Fatalf("MGStage fetch failed: %v", err)
	}
	if rm.Number != "300MIUM-123" || rm.Runtime != 95 || rm.ReleaseDate != "2024-05-01" {
		t.Fatalf("unexpected MGStage metadata: %+v", rm)
	}
	if len(rm.Actors) != 0 {
		t.Fatalf("expected amateur placeholder actors to be excluded, got %+v", rm.Actors)
	}
	if len(rm.PosterURLs) != 1 || rm.PosterURLs[0] != "https://image.mgstage.com/images/mgs/300mium/123/pf_e_300mium-123.jpg" {
		t.Fatalf("unexpected MGStage poster: %v", rm.PosterURLs)
	}
	if rm.Plot != "Great intro line" {
		t.Fatalf("unexpected MGStage plot: %q", rm.Plot)
	}
}

func TestAVSOXSite(t *testing.T) {
	client := &mockHTTPClient{
		responses: map[string]*scraper.HTTPResponse{
			"https://avsox.shop/cn/": {
				StatusCode: http.StatusOK,
				Body:       []byte(`<html><head><meta name="csrf-token" content="tok123"></head></html>`),
			},
		},
		jsonResponses: map[string]*scraper.HTTPResponse{
			"https://avsox.shop/javu/data/api/search": {
				StatusCode: http.StatusOK,
				Body:       []byte(`{"code":200,"data":[{"movieId":"m42","movieFanHao":"010124_001"}]}`),
			},
			"https://avsox.shop/javu/data/api/getMovie": {
				StatusCode: http.StatusOK,
				Body: []byte(`{"code":200,"data":{
					"movieId":"m42",
					"movieFanHao":"010124_001",
					"title_cn":"AVSOX Title",
					"releaseDate":"2024-01-01",
					"length":55,
					"posterSmall":"https://img/small.jpg",
					"posterLarge":"https://img/large.jpg",
					"sampleLarge":["https://img/s1.jpg"],
					"studio":{"studioName_cn":"1Pondo"},
					"star":[{"starName_cn":"Star One"}],
					"genre":[{"genreName_cn":"Uncensored"}]
				}}`),
			},
		},
	}

	rm, err := NewAVSOXSite().Fetch(context.Background(), client, "010124_001", scraper.FetchOptions{})
	if err != nil {
		t.Fatalf("AVSOX fetch failed: %v", err)
	}
	if rm.Number != "010124_001" || rm.Title != "AVSOX Title" || rm.Studio != "1Pondo" || len(rm.Actors) != 1 {
		t.Fatalf("unexpected AVSOX metadata: %+v", rm)
	}
}

func TestD2PassSites(t *testing.T) {
	client := &mockHTTPClient{
		responses: map[string]*scraper.HTTPResponse{
			"https://www.1pondo.tv/dyn/phpauto/movie_details/movie_id/010124_001.json": {
				StatusCode: http.StatusOK,
				Body: []byte(`{
					"MovieID":"010124_001",
					"Title":"1Pondo Title",
					"Desc":"1Pondo Plot",
					"Release":"2024-01-01",
					"Duration":3600,
					"ActressesJa":["Actress 1P"],
					"UCNAME":["Tag1"],
					"Gallery":true,
					"MovieThumb":"https://www.1pondo.tv/thumb.jpg",
					"ThumbHigh":"https://www.1pondo.tv/high.jpg",
					"SampleFiles":[{"FileName":"480p.mp4","URL":"https://v/480.mp4"},{"FileName":"720p.mp4","URL":"https://v/720.mp4"}]
				}`),
			},
			"https://www.1pondo.tv/dyn/dla/json/movie_gallery/010124_001.json": {
				StatusCode: http.StatusOK,
				Body:       []byte(`{"MovieID":"010124_001","Rows":[{"Img":"p1.jpg","Protected":false},{"Img":"p2.jpg","Protected":true}]}`),
			},
		},
	}

	rm, err := NewOnePondoSite().Fetch(context.Background(), client, "010124_001", scraper.FetchOptions{})
	if err != nil {
		t.Fatalf("1Pondo fetch failed: %v", err)
	}
	if rm.Studio != "一本道" || rm.Runtime != 60 || len(rm.TrailerURLs) != 1 || rm.TrailerURLs[0] != "https://v/720.mp4" {
		t.Fatalf("unexpected 1Pondo metadata: %+v", rm)
	}
	if len(rm.Extrafanart) != 1 || rm.Extrafanart[0] != "https://www.1pondo.tv/dyn/dla/images/p1.jpg" {
		t.Fatalf("unexpected 1Pondo extrafanart: %v", rm.Extrafanart)
	}
	// Pattern mismatch should return ErrNotFound without failing
	if _, err := NewTenMusumeSite().Fetch(context.Background(), client, "010124_001", scraper.FetchOptions{}); !errors.Is(err, scraper.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for 10musume on 3-digit suffix, got %v", err)
	}
}

func TestCaribbeanComSite(t *testing.T) {
	html := `<html><body>
		<script>var x = {'movie_id': '010224-001', "sample_flash_url":"https:\/\/v.carib\/s.mp4"};</script>
		<div class="movie-info">
			<h1 itemprop="name">カリビアン作品</h1>
			<p itemprop="description">説明文</p>
			<a itemprop="actor"><span itemprop="name">女優A</span></a>
			<span itemprop="duration" content="T01H15M00S"></span>
			<ul>
				<li><span class="spec-title">配信日</span><span class="spec-content">2024/01/02</span></li>
				<li><span class="spec-title">シリーズ</span><a href="/s">名作シリーズ</a></li>
			</ul>
			<a class="spec-item">タグ1</a>
		</div>
		<div class="movie-gallery">
			<a class="gallery-item" href="/moviepages/010224-001/images/l/001.jpg"></a>
			<a class="gallery-item" href="/member/002.jpg"></a>
		</div>
	</body></html>`

	client := &mockHTTPClient{
		responses: map[string]*scraper.HTTPResponse{
			"https://www.caribbeancom.com/moviepages/010224-001/index.html": {
				StatusCode: http.StatusOK,
				Body:       encodeEUCJP(t, html),
			},
		},
	}

	rm, err := NewCaribbeanComSite().Fetch(context.Background(), client, "010224-001", scraper.FetchOptions{})
	if err != nil {
		t.Fatalf("Caribbeancom fetch failed: %v", err)
	}
	if rm.Title != "カリビアン作品" || rm.Runtime != 75 || rm.ReleaseDate != "2024-01-02" || rm.Series != "名作シリーズ" {
		t.Fatalf("unexpected Caribbeancom metadata: %+v", rm)
	}
	if len(rm.Extrafanart) != 1 || len(rm.TrailerURLs) != 1 || rm.TrailerURLs[0] != "https://v.carib/s.mp4" {
		t.Fatalf("unexpected Caribbeancom media: %+v", rm)
	}
}

func TestHeyzoAndH4610Sites(t *testing.T) {
	heyzoHTML := `<html><head>
		<meta property="og:title" content="Heyzo Sample | HEYZO">
		<meta property="og:image" content="https://www.heyzo.com/contents/3000/0123/images/player_thumbnail.jpg">
		<meta property="og:description" content="Heyzo plot">
		<meta property="og:video" content="https://v.heyzo/0123.m3u8">
	</head><body>
		<div><span>出演</span><span><a href="/a">Heyzo Girl</a></span></div>
		<div><span>配信日</span>2025年6月10日</div>
		<div><span>タグ</span><div><a href="/t">美少女</a></div></div>
		<img src="/contents/3000/0123/gallery/thumbnail_001.jpg">
	</body></html>`

	h4610HTML := `<html><body>
		<script>var cfg = { movie_id: 'ki221218' };</script>
		<script type="application/ld+json">{"name":"H4610","description":"H4610 plot","dateCreated":"2022-12-18T00:00:00","duration":"PT00H45M10S","actor":{"name":"H4610 Actor"},"image":"//img.h4610.com/cover.jpg","video":{"contentUrl":"https://v.h4610.com/s.mp4"}}</script>
		<div class="moviePlay_title"><h1>H4610 Title</h1></div>
		<dl><dt>プレイ内容</dt><dd>タグA　タグB</dd></dl>
	</body></html>`

	client := &mockHTTPClient{
		responses: map[string]*scraper.HTTPResponse{
			"https://www.heyzo.com/movie/0123": {
				StatusCode: http.StatusOK,
				Body:       []byte(heyzoHTML),
			},
			"https://www.h4610.com/moviepages/ki221218/index.html": {
				StatusCode: http.StatusOK,
				Body:       encodeEUCJP(t, h4610HTML),
			},
		},
	}

	hrm, err := NewHeyzoSite().Fetch(context.Background(), client, "HEYZO-0123", scraper.FetchOptions{})
	if err != nil {
		t.Fatalf("HEYZO fetch failed: %v", err)
	}
	if hrm.Title != "Heyzo Sample" || hrm.ReleaseDate != "2025-06-10" || len(hrm.Extrafanart) != 1 {
		t.Fatalf("unexpected HEYZO metadata: %+v", hrm)
	}

	rm4610, err := NewH4610Site().Fetch(context.Background(), client, "H4610-ki221218", scraper.FetchOptions{})
	if err != nil {
		t.Fatalf("H4610 fetch failed: %v", err)
	}
	if rm4610.Title != "H4610 Title" || rm4610.Runtime != 45 || len(rm4610.Tags) != 2 || rm4610.ThumbURLs[0] != "https://img.h4610.com/cover.jpg" {
		t.Fatalf("unexpected H4610 metadata: %+v", rm4610)
	}
}

func TestFC2Sites(t *testing.T) {
	fc2HTML := `<html><head><meta name="description" content="FC2 Plot"></head><body>
		<div data-section="userInfo"></div>
		<div class="items_article_MainitemThumb"><span><img src="//img.fc2/poster.jpg" alt="FC2 Great Video"></span></div>
		<div class="items_article_headerInfo"><ul><li><a href="/s">Seller X</a></li></ul></div>
		<div class="items_article_softDevice"><p>販売日 : 2024/08/09</p></div>
		<ul class="items_article_SampleImagesArea"><li><a href="//img.fc2/s1.jpg"></a></li></ul>
		<a class="tag tagTag">Amateur</a>
	</body></html>`

	ppvdbHTML := `<html><body>
		<h1 class="title">FC2PPVDB Title</h1>
		<a href="/actresses/1">Girl Z</a>
		<a href="/tags/1">Cute</a>
		<div class="article-image"><img src="https://fc2ppvdb.com/cover.jpg"></div>
		<time datetime="2024-08-09">2024-08-09</time>
	</body></html>`

	client := &mockHTTPClient{
		responses: map[string]*scraper.HTTPResponse{
			"https://adult.contents.fc2.com/article/1234567/": {StatusCode: http.StatusOK, Body: []byte(fc2HTML)},
			"https://fc2ppvdb.com/articles/1234567":           {StatusCode: http.StatusOK, Body: []byte(ppvdbHTML)},
		},
	}

	r1, err := NewFC2Site().Fetch(context.Background(), client, "FC2-PPV-1234567", scraper.FetchOptions{})
	if err != nil {
		t.Fatalf("FC2 fetch failed: %v", err)
	}
	if r1.Title != "FC2 Great Video" || r1.Studio != "Seller X" || r1.ReleaseDate != "2024-08-09" {
		t.Fatalf("unexpected FC2 metadata: %+v", r1)
	}

	r2, err := NewFC2PPVDBSite().Fetch(context.Background(), client, "FC2-PPV-1234567", scraper.FetchOptions{})
	if err != nil {
		t.Fatalf("FC2PPVDB fetch failed: %v", err)
	}
	if r2.Title != "FC2PPVDB Title" || len(r2.Actors) != 1 || r2.Actors[0].Name != "Girl Z" {
		t.Fatalf("unexpected FC2PPVDB metadata: %+v", r2)
	}
}

func TestChineseAggJavLibThePornDBAndGetchu(t *testing.T) {
	client := &mockHTTPClient{
		responses: map[string]*scraper.HTTPResponse{
			"https://airav.io/search_result?kw=MD-0100": {
				StatusCode: http.StatusOK,
				Body:       []byte(`<div class="oneVideo"><a href="/video/MD-0100"><h5>MD-0100 Airav Title</h5></a></div>`),
			},
			"https://airav.io/video/MD-0100": {
				StatusCode: http.StatusOK,
				Body:       []byte(`<meta property="og:image" content="/img/md.jpg"><div class="video-title"><h1>MD-0100 Airav Title</h1></div><li>番号:<span>MD-0100</span></li><a href="/actor?id=1">Actress M</a><a href="/tag?fid=1">Madou</a>`),
			},
			"https://iqqbl.com/cn/search.php?kw=MD-0100": {
				StatusCode: http.StatusOK,
				Body:       []byte(`<span class="title"><a href="/cn/player.php?id=1" title="中文标题 MD-0100">x</a></span>`),
			},
			"https://iqqbl.com/cn/player.php?id=1": {
				StatusCode: http.StatusOK,
				Body:       []byte(`<meta property="og:image" content="https://img/iqq.jpg"><h1 class="h4 b">中文标题 MD-0100</h1><div class="number">MD-0100</div><div class="date">2024/02/03</div><div class="intro"><p>简介：测试剧情</p></div><script>var p={all_vtt:"/x-3600.vtt"};</script>`),
			},
			"https://freejavbt.com/search/SSIS-001": {
				StatusCode: http.StatusOK,
				Body:       []byte(`<div class="category-page video-list-item"><a href="/zh/SSIS-001">x</a></div>`),
			},
			"https://freejavbt.com/zh/SSIS-001": {
				StatusCode: http.StatusOK,
				Body:       []byte(`<link rel="canonical" href="https://freejavbt.com/zh/SSIS-001"><meta property="og:image" content="https://img/fj.jpg"><h1>SSIS-001 Free Title 免費AV在線看</h1><div class="single-video-meta">Date: 2024-03-15</div><div class="single-video-meta">Length: 120 min</div><a class="actress">Actress F</a>`),
			},
			"https://www.javlibrary.com/cn/vl_searchbyid.php?keyword=SSIS-001": {
				StatusCode: http.StatusOK,
				FinalURL:   "https://www.javlibrary.com/cn/?v=javli123",
				Body:       []byte(`<link rel="canonical" href="https://www.javlibrary.com/cn/?v=javli123"><div id="video_id"><table><tr><td class="text">SSIS-001</td></tr></table></div><h3 class="post-title"><a href="#">SSIS-001 JavLib Title</a></h3><div id="video_date"><table><tr><td class="text">2024-03-15</td></tr></table></div><div id="video_length"><table><tr><td><span class="text">120</span></td></tr></table></div><span class="score">(8.75)</span><span class="cast"><span class="star"><a href="#">Actor L</a></span></span><img id="video_jacket_img" src="//pics.dmm.co.jp/l.jpg">`),
			},
			"https://api.theporndb.net/movies?parse=Blacked.26.03.29&per_page=25": {
				StatusCode: http.StatusOK,
				Body:       []byte(`{"data":[]}`),
			},
			"https://api.theporndb.net/scenes?parse=Blacked.26.03.29&per_page=25": {
				StatusCode: http.StatusOK,
				Body:       []byte(`{"data":[{"id":"sc1","slug":"blacked-scene","type":"scene","title":"Western Scene","date":"2026-03-29","duration":2400,"rating":4.5,"site":{"name":"Blacked"},"performers":[{"name":"Jane Doe","extra":{"gender":"Female"}}],"posters":{"full":"https://tpdb/p.jpg"},"background":{"small":"https://tpdb/bg.jpg"}}]}`),
			},
			"http://www.getchu.com/php/nsearch.phtml?search_keyword=GETCHU-12345&gc=gc": {
				StatusCode: http.StatusOK,
				Body:       []byte(`<a href="/soft.phtml?id=12345">item</a>`),
			},
			"http://www.getchu.com/soft.phtml?id=12345": {
				StatusCode: http.StatusOK,
				Body:       []byte(`<h1 id="soft-title">Getchu Anime Title</h1><img class="product_img" src="/brand/12345.jpg"><table><tr><td>発売日</td><td>2024/04/01</td></tr><tr><td>ブランド</td><td><a href="/b">PinkPineapple</a></td></tr></table>`),
			},
		},
	}

	if rm, err := NewAiravSite().Fetch(context.Background(), client, "MD-0100", scraper.FetchOptions{}); err != nil || rm.Title != "Airav Title" {
		t.Fatalf("Airav failed: rm=%+v err=%v", rm, err)
	}
	if rm, err := NewIqqtvSite().Fetch(context.Background(), client, "MD-0100", scraper.FetchOptions{}); err != nil || rm.Runtime != 60 || rm.Plot != "测试剧情" {
		t.Fatalf("Iqqtv failed: rm=%+v err=%v", rm, err)
	}
	if rm, err := NewFreeJavBTSite().Fetch(context.Background(), client, "SSIS-001", scraper.FetchOptions{}); err != nil || rm.Title != "Free Title" || rm.Runtime != 120 {
		t.Fatalf("FreeJavBT failed: rm=%+v err=%v", rm, err)
	}
	if rm, err := NewJavLibrarySite().Fetch(context.Background(), client, "SSIS-001", scraper.FetchOptions{}); err != nil || rm.Title != "JavLib Title" || rm.Score == nil || *rm.Score != 8.75 {
		t.Fatalf("JavLibrary failed: rm=%+v err=%v", rm, err)
	}
	// ThePornDB requires API token
	if _, err := NewThePornDBSite().Fetch(context.Background(), client, "Blacked.26.03.29", scraper.FetchOptions{ContentType: "western"}); !errors.Is(err, scraper.ErrLoginRequired) {
		t.Fatalf("expected ErrLoginRequired without token, got %v", err)
	}
	if rm, err := NewThePornDBSite().Fetch(context.Background(), client, "Blacked.26.03.29", scraper.FetchOptions{APIToken: "secret", ContentType: "western"}); err != nil || rm.Title != "Western Scene" || rm.Runtime != 40 {
		t.Fatalf("ThePornDB failed: rm=%+v err=%v", rm, err)
	}
	if rm, err := NewGetchuSite().Fetch(context.Background(), client, "GETCHU-12345", scraper.FetchOptions{}); err != nil || rm.Studio != "PinkPineapple" {
		t.Fatalf("Getchu failed: rm=%+v err=%v", rm, err)
	}
}

func TestKin8FC2ClubAndXCitySites(t *testing.T) {
	kin8HTML := `<html><head>
		<meta property="og:title" content="Kin8 Sample Title | 金髪天國">
		<meta property="og:image" content="//www.kin8tengoku.com/moviepages/0042/images/l.jpg">
	</head><body>
		<div class="Movie_Detail_actor_wrap"><a href="/a/1">Alice</a><a href="/a/2">Beth</a></div>
		<div class="Movie_Detail_actor-type"><a href="/t/1">Blonde</a></div>
	</body></html>`

	fc2clubHTML := `<html><body>
		<div class="show-top-grids">
			<h3>FC2Club Sample Title</h3>
			<img src="/uploadfile/2024/0801/cover.jpg">
		</div>
		<ul class="slides"><li><h5 class="title">Seller Club</h5></li></ul>
		<p>影片日期：2024-08-01</p>
		<a href="/tag/amateur/">Amateur</a>
	</body></html>`

	xcitySearchHTML := `<html><body>
		<table class="resultList">
			<tr><td><a href="/avod/detail/?id=999">Wrong Item</a></td></tr>
			<tr><td><a href="/avod/detail/?id=123">Right Item</a></td></tr>
		</table>
	</body></html>`

	xcityWrongHTML := `<html><body><span id="hinban">ABP-999</span></body></html>`
	xcityDetailHTML := `<html><body>
		<span id="program_detail_title">XCity Sample Title</span>
		<span id="hinban">SSIS-001</span>
		<span id="program_detail_maker_name">S1 NO.1 STYLE</span>
		<span id="program_detail_label_name">S1 Label</span>
		<p class="lead">XCity plot line</p>
		<ul>
			<li><span>出演</span><a href="/idol/detail/?id=1">Actor X</a></li>
			<li><span>ジャンル</span><a href="/avod/genre/?id=1">HD</a></li>
			<li><span>シリーズ</span><a href="/avod/series/?id=1">Best Series</a></li>
			<li><span>発売日</span>2024/03/15</li>
			<li><span>収録時間</span>120分</li>
		</ul>
		<div class="photo">
			<a href="//faws.xcity.jp/package-b/ssis001.jpg"><img src="//faws.xcity.jp/package-s/ssis001.jpg"></a>
		</div>
		<div id="sample_images">
			<a href="//faws.xcity.jp/scene/small/s1.jpg"></a>
		</div>
	</body></html>`

	client := &mockHTTPClient{
		responses: map[string]*scraper.HTTPResponse{
			"https://www.kin8tengoku.com/movie/0042":              {StatusCode: http.StatusOK, Body: []byte(kin8HTML)},
			"https://fc2club.top/html/FC2-7654321.html":           {StatusCode: http.StatusOK, Body: []byte(fc2clubHTML)},
			"https://xcity.jp/result_published/?q=SSIS001&num=30": {StatusCode: http.StatusOK, Body: []byte(xcitySearchHTML)},
			"https://xcity.jp/avod/detail/?id=999":                {StatusCode: http.StatusOK, Body: []byte(xcityWrongHTML)},
			"https://xcity.jp/avod/detail/?id=123":                {StatusCode: http.StatusOK, Body: []byte(xcityDetailHTML)},
		},
	}

	// Kin8
	krm, err := NewKin8Site().Fetch(context.Background(), client, "KIN8-42", scraper.FetchOptions{})
	if err != nil {
		t.Fatalf("Kin8 fetch failed: %v", err)
	}
	if krm.Number != "KIN8-0042" || krm.Title != "Kin8 Sample Title" || len(krm.Actors) != 2 || len(krm.Tags) != 1 {
		t.Fatalf("unexpected Kin8 metadata: %+v", krm)
	}
	if krm.ThumbURLs[0] != "https://www.kin8tengoku.com/moviepages/0042/images/l.jpg" {
		t.Fatalf("unexpected Kin8 thumb: %v", krm.ThumbURLs)
	}
	if _, err := NewKin8Site().Fetch(context.Background(), client, "HEYZO-0042", scraper.FetchOptions{}); !errors.Is(err, scraper.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for Kin8 on HEYZO prefix, got %v", err)
	}

	// FC2Club
	crm, err := NewFC2ClubSite().Fetch(context.Background(), client, "FC2-PPV-7654321", scraper.FetchOptions{})
	if err != nil {
		t.Fatalf("FC2Club fetch failed: %v", err)
	}
	if crm.Number != "FC2-PPV-7654321" || crm.Title != "FC2Club Sample Title" || crm.ReleaseDate != "2024-08-01" || len(crm.Actors) != 1 {
		t.Fatalf("unexpected FC2Club metadata: %+v", crm)
	}
	if crm.ThumbURLs[0] != "https://fc2club.top/uploadfile/2024/0801/cover.jpg" {
		t.Fatalf("unexpected FC2Club thumb: %v", crm.ThumbURLs)
	}

	// XCity
	xrm, err := NewXCitySite().Fetch(context.Background(), client, "SSIS-001", scraper.FetchOptions{})
	if err != nil {
		t.Fatalf("XCity fetch failed: %v", err)
	}
	if xrm.Number != "SSIS-001" || xrm.Title != "XCity Sample Title" || xrm.Studio != "S1 NO.1 STYLE" || xrm.Runtime != 120 || xrm.ReleaseDate != "2024-03-15" {
		t.Fatalf("unexpected XCity metadata: %+v", xrm)
	}
	if xrm.ThumbURLs[0] != "https://faws.xcity.jp/package-b/ssis001.jpg" || xrm.PosterURLs[0] != "https://faws.xcity.jp/package-s/ssis001.jpg" {
		t.Fatalf("unexpected XCity images: thumb=%v poster=%v", xrm.ThumbURLs, xrm.PosterURLs)
	}
	if len(xrm.Extrafanart) != 1 || xrm.Extrafanart[0] != "https://faws.xcity.jp/scene/large/s1.jpg" {
		t.Fatalf("unexpected XCity extrafanart: %v", xrm.Extrafanart)
	}
}
