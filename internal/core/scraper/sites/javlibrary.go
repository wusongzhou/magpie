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
	reJavLibInt   = regexp.MustCompile(`(\d+)`)
	reJavLibScore = regexp.MustCompile(`\(([\d.]+)\)`)
)

type JavLibrarySite struct{}

func NewJavLibrarySite() *JavLibrarySite { return &JavLibrarySite{} }

func (s *JavLibrarySite) Name() string            { return scraper.SiteJavLibrary }
func (s *JavLibrarySite) DisplayName() string     { return "JavLibrary" }
func (s *JavLibrarySite) DefaultBaseURL() string  { return "https://www.javlibrary.com" }
func (s *JavLibrarySite) SameOriginReferer() bool { return false }

func (s *JavLibrarySite) Fetch(ctx context.Context, client scraper.HTTPClient, number string, opts scraper.FetchOptions) (*scraper.RawMetadata, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = s.DefaultBaseURL()
	}
	cookies := scraper.ParseCookieString(opts.Cookie)
	searchURL := fmt.Sprintf("%s/cn/vl_searchbyid.php?keyword=%s", baseURL, url.QueryEscape(strings.TrimSpace(number)))

	resp, err := client.Get(ctx, searchURL, nil, cookies)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == 403 {
		return nil, scraper.ErrBlocked
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("javlibrary search HTTP %d", resp.StatusCode)
	}

	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(resp.Body))
	if err != nil {
		return nil, fmt.Errorf("parse javlibrary search: %w", err)
	}

	var detailDoc *goquery.Document
	detailURL := resp.FinalURL

	if doc.Find("div.video").Length() == 0 {
		// Redirected directly to detail page.
		detailNum := scraper.CleanText(doc.Find("div#video_id td.text").First().Text())
		if detailNum == "" || parsing.SelectNumberIndex([]string{detailNum}, number) < 0 {
			return nil, scraper.ErrNotFound
		}
		if canon, ok := doc.Find(`link[rel="canonical"]`).Attr("href"); ok && strings.TrimSpace(canon) != "" {
			detailURL = scraper.ResolveURL(searchURL, canon)
		}
		detailDoc = doc
	} else {
		var picked, fallback string
		target := strings.ToUpper(strings.TrimSpace(number))
		doc.Find("div.video").EachWithBreak(func(_ int, sel *goquery.Selection) bool {
			a := sel.Find("a[href]").First()
			href, ok := a.Attr("href")
			if !ok || strings.TrimSpace(href) == "" {
				return true
			}
			full := scraper.ResolveURL(searchURL, href)
			if fallback == "" {
				fallback = full
			}
			title, _ := a.Attr("title")
			if strings.Contains(strings.ToUpper(title), target) {
				picked = full
				return false
			}
			return true
		})
		if picked == "" {
			picked = fallback
		}
		if picked == "" {
			return nil, scraper.ErrNotFound
		}
		detailURL = picked
		dResp, err := client.Get(ctx, detailURL, nil, cookies)
		if err != nil {
			return nil, err
		}
		if dResp.StatusCode >= 400 {
			return nil, fmt.Errorf("javlibrary detail HTTP %d", dResp.StatusCode)
		}
		detailDoc, err = goquery.NewDocumentFromReader(bytes.NewReader(dResp.Body))
		if err != nil {
			return nil, fmt.Errorf("parse javlibrary detail: %w", err)
		}
	}

	foundNum := scraper.CleanText(detailDoc.Find("div#video_id td.text").First().Text())
	if foundNum == "" {
		return nil, scraper.ErrNotFound
	}
	title := scraper.CleanText(detailDoc.Find("h3.post-title a").First().Text())
	if strings.HasPrefix(strings.ToUpper(title), strings.ToUpper(foundNum)) {
		title = strings.TrimSpace(title[len(foundNum):])
	}

	rm := &scraper.RawMetadata{
		Site:        s.Name(),
		Number:      foundNum,
		Title:       title,
		ReleaseDate: scraper.CleanText(detailDoc.Find("div#video_date td.text").First().Text()),
		Director:    scraper.CleanText(detailDoc.Find("div#video_director td.text a").First().Text()),
		Studio:      scraper.CleanText(detailDoc.Find("div#video_maker td.text a").First().Text()),
		Publisher:   scraper.CleanText(detailDoc.Find("div#video_label td.text a").First().Text()),
		ScoreMax:    10.0,
		SourceURL:   detailURL,
	}

	if rt := detailDoc.Find("div#video_length span.text").First().Text(); rt != "" {
		if m := reJavLibInt.FindStringSubmatch(rt); len(m) == 2 {
			rm.Runtime, _ = strconv.Atoi(m[1])
		}
	}
	if sc := detailDoc.Find("span.score").First().Text(); sc != "" {
		if m := reJavLibScore.FindStringSubmatch(sc); len(m) == 2 {
			if v, err := strconv.ParseFloat(m[1], 64); err == nil {
				rm.Score = &v
			}
		}
	}
	detailDoc.Find("span.cast span.star a").Each(func(_ int, a *goquery.Selection) {
		if name := scraper.CleanText(a.Text()); name != "" {
			rm.Actors = append(rm.Actors, scraper.RawActor{Name: name})
		}
	})
	detailDoc.Find("div#video_genres span.genre a").Each(func(_ int, a *goquery.Selection) {
		if tag := scraper.CleanText(a.Text()); tag != "" {
			rm.Tags = append(rm.Tags, tag)
		}
	})
	if cover, ok := detailDoc.Find("img#video_jacket_img").Attr("src"); ok && strings.TrimSpace(cover) != "" {
		rm.ThumbURLs = []string{ensureHTTPS(cover)}
	}

	return rm, nil
}
