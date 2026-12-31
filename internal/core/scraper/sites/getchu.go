package sites

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"magpie/internal/core/scraper"
)

type GetchuSite struct{}

func NewGetchuSite() *GetchuSite { return &GetchuSite{} }

func (s *GetchuSite) Name() string            { return scraper.SiteGetchu }
func (s *GetchuSite) DisplayName() string     { return "Getchu" }
func (s *GetchuSite) DefaultBaseURL() string  { return "http://www.getchu.com" }
func (s *GetchuSite) SameOriginReferer() bool { return false }

func (s *GetchuSite) Fetch(ctx context.Context, client scraper.HTTPClient, number string, opts scraper.FetchOptions) (*scraper.RawMetadata, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = s.DefaultBaseURL()
	}
	cookies := scraper.ParseCookieString(opts.Cookie)
	if _, ok := cookies["getchu_adalt_flag"]; !ok {
		cookies["getchu_adalt_flag"] = "getchu.com"
	}
	if _, ok := cookies["gc"]; !ok {
		cookies["gc"] = "gc"
	}

	searchURL := fmt.Sprintf("%s/php/nsearch.phtml?search_keyword=%s&gc=gc", baseURL, url.QueryEscape(strings.TrimSpace(number)))
	resp, err := client.Get(ctx, searchURL, nil, cookies)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("getchu search HTTP %d", resp.StatusCode)
	}

	sDoc, err := goquery.NewDocumentFromReader(bytes.NewReader(resp.Body))
	if err != nil {
		return nil, fmt.Errorf("parse getchu search: %w", err)
	}

	detailHref, ok := sDoc.Find(`a[href*="soft.phtml"]`).First().Attr("href")
	if !ok || strings.TrimSpace(detailHref) == "" {
		return nil, scraper.ErrNotFound
	}
	detailURL := scraper.ResolveURL(baseURL, detailHref)

	dResp, err := client.Get(ctx, detailURL, nil, cookies)
	if err != nil {
		return nil, err
	}
	if dResp.StatusCode == 404 {
		return nil, scraper.ErrNotFound
	}
	if dResp.StatusCode >= 400 {
		return nil, fmt.Errorf("getchu detail HTTP %d", dResp.StatusCode)
	}

	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(dResp.Body))
	if err != nil {
		return nil, fmt.Errorf("parse getchu detail: %w", err)
	}

	title := scraper.CleanText(doc.Find("h1#soft-title").First().Text())
	if title == "" {
		return nil, scraper.ErrNotFound
	}

	rm := &scraper.RawMetadata{
		Site:      s.Name(),
		Number:    strings.ToUpper(strings.TrimSpace(number)),
		Title:     title,
		SourceURL: detailURL,
	}

	if cover, ok := doc.Find("img.product_img").First().Attr("src"); ok && strings.TrimSpace(cover) != "" {
		rm.ThumbURLs = []string{scraper.ResolveURL(baseURL, cover)}
	}
	doc.Find("table tr").Each(func(_ int, tr *goquery.Selection) {
		tds := tr.Find("td")
		if tds.Length() < 2 {
			return
		}
		label := scraper.CleanText(tds.Eq(0).Text())
		val := tds.Eq(1)
		switch {
		case strings.Contains(label, "発売日"):
			rm.ReleaseDate = strings.ReplaceAll(scraper.CleanText(val.Text()), "/", "-")
		case strings.Contains(label, "ブランド"):
			rm.Studio = scraper.CleanText(val.Find("a").First().Text())
		}
	})
	doc.Find(`a[href*="genre"]`).Each(func(_ int, a *goquery.Selection) {
		if tag := scraper.CleanText(a.Text()); tag != "" {
			rm.Tags = append(rm.Tags, tag)
		}
	})

	return rm, nil
}
