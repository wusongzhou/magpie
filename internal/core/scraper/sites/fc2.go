package sites

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"magpie/internal/core/scraper"
)

var (
	reFC2Prefix  = regexp.MustCompile(`(?i)^FC2[-_\s]*(?:PPV[-_\s]*)?`)
	reFC2Digits  = regexp.MustCompile(`^\d+$`)
	reFC2SlashDt = regexp.MustCompile(`(\d{4}/\d{1,2}/\d{1,2})`)
	reFC2AnyDate = regexp.MustCompile(`(\d{4}[-/]\d{1,2}[-/]\d{1,2})`)
)

func fc2CleanDigits(number string) string {
	s := reFC2Prefix.ReplaceAllString(strings.TrimSpace(number), "")
	s = strings.Trim(s, "-_ ")
	if !reFC2Digits.MatchString(s) {
		return ""
	}
	return s
}

func ensureHTTPS(raw string) string {
	u := strings.TrimSpace(raw)
	if strings.HasPrefix(u, "//") {
		return "https:" + u
	}
	return u
}

type FC2Site struct{}

func NewFC2Site() *FC2Site { return &FC2Site{} }

func (s *FC2Site) Name() string            { return scraper.SiteFC2 }
func (s *FC2Site) DisplayName() string     { return "FC2 Contents" }
func (s *FC2Site) DefaultBaseURL() string  { return "https://adult.contents.fc2.com" }
func (s *FC2Site) SameOriginReferer() bool { return false }

func (s *FC2Site) Fetch(ctx context.Context, client scraper.HTTPClient, number string, opts scraper.FetchOptions) (*scraper.RawMetadata, error) {
	digits := fc2CleanDigits(number)
	if digits == "" {
		return nil, scraper.ErrNotFound
	}
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = s.DefaultBaseURL()
	}
	cookies := scraper.ParseCookieString(opts.Cookie)
	detailURL := fmt.Sprintf("%s/article/%s/", baseURL, digits)

	resp, err := client.Get(ctx, detailURL, nil, cookies)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == 404 {
		return nil, scraper.ErrNotFound
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("fc2 HTTP %d", resp.StatusCode)
	}

	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(resp.Body))
	if err != nil {
		return nil, fmt.Errorf("parse fc2: %w", err)
	}
	if doc.Find(`div[data-section="userInfo"]`).Length() == 0 {
		return nil, scraper.ErrNotFound
	}

	title, _ := doc.Find("div.items_article_MainitemThumb img").First().Attr("alt")
	title = scraper.CleanText(title)
	if title == "" {
		return nil, scraper.ErrNotFound
	}

	rm := &scraper.RawMetadata{
		Site:      s.Name(),
		Number:    "FC2-PPV-" + digits,
		Title:     title,
		SourceURL: detailURL,
	}

	doc.Find("ul.items_article_SampleImagesArea li a").Each(func(_ int, a *goquery.Selection) {
		if href, ok := a.Attr("href"); ok && strings.TrimSpace(href) != "" {
			rm.Extrafanart = append(rm.Extrafanart, ensureHTTPS(href))
		}
	})
	if len(rm.Extrafanart) > 0 {
		rm.ThumbURLs = []string{rm.Extrafanart[0]}
	}
	if poster, ok := doc.Find("div.items_article_MainitemThumb span img").First().Attr("src"); ok && strings.TrimSpace(poster) != "" {
		rm.PosterURLs = []string{ensureHTTPS(poster)}
	}
	doc.Find("div.items_article_softDevice p").Each(func(_ int, p *goquery.Selection) {
		txt := p.Text()
		if strings.Contains(txt, "販売日") {
			if m := reFC2SlashDt.FindStringSubmatch(txt); len(m) == 2 {
				rm.ReleaseDate = strings.ReplaceAll(m[1], "/", "-")
			}
		}
	})
	rm.Studio = scraper.CleanText(doc.Find("div.items_article_headerInfo ul li").Last().Find("a").First().Text())
	doc.Find("a.tag.tagTag").Each(func(_ int, a *goquery.Selection) {
		if tag := scraper.CleanText(a.Text()); tag != "" {
			rm.Tags = append(rm.Tags, tag)
		}
	})
	if desc, ok := doc.Find(`meta[name="description"]`).Attr("content"); ok {
		rm.Plot = scraper.CleanText(desc)
	}

	return rm, nil
}

type FC2PPVDBSite struct{}

func NewFC2PPVDBSite() *FC2PPVDBSite { return &FC2PPVDBSite{} }

func (s *FC2PPVDBSite) Name() string            { return scraper.SiteFC2PPVDB }
func (s *FC2PPVDBSite) DisplayName() string     { return "FC2PPVDB" }
func (s *FC2PPVDBSite) DefaultBaseURL() string  { return "https://fc2ppvdb.com" }
func (s *FC2PPVDBSite) SameOriginReferer() bool { return false }

func (s *FC2PPVDBSite) Fetch(ctx context.Context, client scraper.HTTPClient, number string, opts scraper.FetchOptions) (*scraper.RawMetadata, error) {
	digits := fc2CleanDigits(number)
	if digits == "" {
		return nil, scraper.ErrNotFound
	}
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = s.DefaultBaseURL()
	}
	cookies := scraper.ParseCookieString(opts.Cookie)
	detailURL := fmt.Sprintf("%s/articles/%s", baseURL, digits)

	resp, err := client.Get(ctx, detailURL, nil, cookies)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == 404 {
		return nil, scraper.ErrNotFound
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("fc2ppvdb HTTP %d", resp.StatusCode)
	}

	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(resp.Body))
	if err != nil {
		return nil, fmt.Errorf("parse fc2ppvdb: %w", err)
	}

	title := scraper.CleanText(doc.Find("h1.title, h2.title").First().Text())
	if title == "" {
		return nil, scraper.ErrNotFound
	}

	rm := &scraper.RawMetadata{
		Site:      s.Name(),
		Number:    "FC2-PPV-" + digits,
		Title:     title,
		SourceURL: detailURL,
	}

	doc.Find(`a[href*="/actresses/"]`).Each(func(_ int, a *goquery.Selection) {
		if name := scraper.CleanText(a.Text()); name != "" {
			rm.Actors = append(rm.Actors, scraper.RawActor{Name: name})
		}
	})
	doc.Find(`a[href*="/tags/"]`).Each(func(_ int, a *goquery.Selection) {
		if tag := scraper.CleanText(a.Text()); tag != "" {
			rm.Tags = append(rm.Tags, tag)
		}
	})
	if cover, ok := doc.Find("div.article-image img").First().Attr("src"); ok && strings.TrimSpace(cover) != "" {
		rm.ThumbURLs = []string{scraper.ResolveURL(baseURL, cover)}
	}
	if dt, ok := doc.Find("time").First().Attr("datetime"); ok && strings.TrimSpace(dt) != "" {
		rm.ReleaseDate = strings.ReplaceAll(strings.TrimSpace(dt), "/", "-")
	} else if tText := scraper.CleanText(doc.Find("time").First().Text()); tText != "" {
		if m := reFC2AnyDate.FindStringSubmatch(tText); len(m) == 2 {
			rm.ReleaseDate = strings.ReplaceAll(m[1], "/", "-")
		}
	}

	return rm, nil
}
