package sites

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"magpie/internal/core/parsing"
	"magpie/internal/core/scraper"
)

var (
	reJavDBInt   = regexp.MustCompile(`(\d+)`)
	reJavDBScore = regexp.MustCompile(`(\d+(?:\.\d+)?)`)
)

type JavDBSite struct{}

func NewJavDBSite() *JavDBSite {
	return &JavDBSite{}
}

func (s *JavDBSite) Name() string            { return scraper.SiteJavDB }
func (s *JavDBSite) DisplayName() string     { return "JavDB" }
func (s *JavDBSite) DefaultBaseURL() string  { return "https://javdb.com" }
func (s *JavDBSite) SameOriginReferer() bool { return false }

func isJavDBLoginPage(doc *goquery.Document) bool {
	found := false
	doc.Find("form.auth-view").Each(func(_ int, sel *goquery.Selection) {
		if sel.Find(`input[type="password"]`).Length() == 0 {
			return
		}
		if sel.ParentsFiltered("div.modal").Length() > 0 {
			return
		}
		found = true
	})
	return found
}

func (s *JavDBSite) Fetch(ctx context.Context, client scraper.HTTPClient, number string, opts scraper.FetchOptions) (*scraper.RawMetadata, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = s.DefaultBaseURL()
	}

	cookies := scraper.ParseCookieString(opts.Cookie)
	searchURL := fmt.Sprintf("%s/search?q=%s&locale=zh", baseURL, url.QueryEscape(strings.TrimSpace(number)))

	sResp, err := client.Get(ctx, searchURL, nil, cookies)
	if err != nil {
		return nil, err
	}
	if sResp.StatusCode == 403 {
		return nil, scraper.ErrBlocked
	}
	if sResp.StatusCode >= 400 {
		return nil, fmt.Errorf("javdb search HTTP %d", sResp.StatusCode)
	}

	sDoc, err := goquery.NewDocumentFromReader(bytes.NewReader(sResp.Body))
	if err != nil {
		return nil, fmt.Errorf("parse javdb search: %w", err)
	}
	if isJavDBLoginPage(sDoc) {
		return nil, scraper.ErrLoginRequired
	}

	type candidate struct {
		url    string
		number string
	}
	var cands []candidate
	var numbers []string
	sDoc.Find("a.box").Each(func(_ int, sel *goquery.Selection) {
		href, ok := sel.Attr("href")
		if !ok || strings.TrimSpace(href) == "" {
			return
		}
		found := scraper.CleanText(sel.Find("div.video-title strong").First().Text())
		if found == "" {
			return
		}
		cands = append(cands, candidate{
			url:    scraper.ResolveURL(baseURL, href),
			number: found,
		})
		numbers = append(numbers, found)
	})

	idx := parsing.SelectNumberIndex(numbers, number)
	if idx < 0 {
		return nil, scraper.ErrNotFound
	}

	detailURL := cands[idx].url
	dResp, err := client.Get(ctx, detailURL, nil, cookies)
	if err != nil {
		return nil, err
	}
	if dResp.StatusCode == 403 {
		return nil, scraper.ErrBlocked
	}
	if dResp.StatusCode >= 400 {
		return nil, fmt.Errorf("javdb detail HTTP %d", dResp.StatusCode)
	}

	dDoc, err := goquery.NewDocumentFromReader(bytes.NewReader(dResp.Body))
	if err != nil {
		return nil, fmt.Errorf("parse javdb detail: %w", err)
	}
	if isJavDBLoginPage(dDoc) {
		return nil, scraper.ErrLoginRequired
	}

	meta, ok := s.parseDetail(dDoc, detailURL)
	if !ok {
		return nil, scraper.ErrNotFound
	}
	return meta, nil
}

func (s *JavDBSite) parseDetail(doc *goquery.Document, pageURL string) (*scraper.RawMetadata, bool) {
	number, _ := doc.Find("a.copy-to-clipboard").First().Attr("data-clipboard-text")
	number = scraper.CleanText(number)

	title := scraper.CleanText(doc.Find("h2.title strong.current-title").First().Text())
	if title == "" {
		title = scraper.CleanText(doc.Find("h2.title").First().Text())
	}

	var releaseDate, studio, publisher, series, director string
	var runtime int
	var tags []string
	var actors []scraper.RawActor

	doc.Find(".panel-block").Each(func(_ int, block *goquery.Selection) {
		label := scraper.CleanText(block.Find("strong").First().Text())
		valSpan := block.Find("span.value").First()
		if valSpan.Length() == 0 {
			valSpan = block.Find("span").First()
		}

		switch {
		case strings.Contains(label, "番號") && number == "":
			number = scraper.CleanText(valSpan.Text())
		case strings.Contains(label, "日期"):
			releaseDate = scraper.CleanText(valSpan.Text())
		case strings.Contains(label, "時長"):
			if m := reJavDBInt.FindStringSubmatch(valSpan.Text()); len(m) == 2 {
				runtime, _ = strconv.Atoi(m[1])
			}
		case strings.Contains(label, "導演"):
			director = scraper.CleanText(valSpan.Find("a").First().Text())
		case strings.Contains(label, "片商"):
			studio = scraper.CleanText(valSpan.Find("a").First().Text())
		case strings.Contains(label, "發行"):
			publisher = scraper.CleanText(valSpan.Find("a").First().Text())
		case strings.Contains(label, "系列"):
			series = scraper.CleanText(valSpan.Find("a").First().Text())
		case strings.Contains(label, "類別"):
			valSpan.Find("a").Each(func(_ int, a *goquery.Selection) {
				if t := scraper.CleanText(a.Text()); t != "" {
					tags = append(tags, t)
				}
			})
		case strings.Contains(label, "演員"):
			valSpan.Find("a").Each(func(_ int, a *goquery.Selection) {
				// JavDB renders cast aliases (別名) as separate links carrying the
				// "symbol-name" class; skip them so an actress's alias is not
				// recorded as another performer.
				if a.HasClass("symbol-name") {
					return
				}
				name := scraper.CleanText(a.Text())
				if name == "" {
					return
				}
				gender := "male"
				if a.HasClass("actor-female") {
					gender = "female"
				}
				actors = append(actors, scraper.RawActor{Name: name, Gender: gender})
			})
		}
	})

	if number == "" {
		return nil, false
	}

	var thumbURLs []string
	if src, ok := doc.Find("img.video-cover").First().Attr("src"); ok && strings.TrimSpace(src) != "" {
		thumbURLs = []string{scraper.ResolveURL(pageURL, src)}
	}

	var score *float64
	scoreStars := doc.Find("span.score-stars").First()
	if scoreStars.Length() > 0 {
		parentText := scraper.CleanText(scoreStars.Parent().Text())
		if m := reJavDBScore.FindStringSubmatch(parentText); len(m) == 2 {
			if val, err := strconv.ParseFloat(m[1], 64); err == nil {
				score = &val
			}
		}
	}

	var extrafanart []string
	doc.Find("div.tile-images.preview-images a.tile-item").Each(func(_ int, sel *goquery.Selection) {
		if href, ok := sel.Attr("href"); ok && strings.TrimSpace(href) != "" {
			extrafanart = append(extrafanart, scraper.ResolveURL(pageURL, href))
		}
	})

	var trailerURLs []string
	if src, ok := doc.Find("video#preview-video source").First().Attr("src"); ok && strings.TrimSpace(src) != "" {
		trailerURLs = []string{scraper.ResolveURL(pageURL, src)}
	}

	return &scraper.RawMetadata{
		Site:        s.Name(),
		Number:      number,
		Title:       title,
		ReleaseDate: releaseDate,
		Runtime:     runtime,
		Studio:      studio,
		Publisher:   publisher,
		Series:      series,
		Director:    director,
		Actors:      actors,
		Tags:        tags,
		ThumbURLs:   thumbURLs,
		Extrafanart: extrafanart,
		TrailerURLs: trailerURLs,
		Score:       score,
		ScoreMax:    5.0,
		SourceURL:   pageURL,
	}, true
}
