package sites

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"magpie/internal/core/scraper"
)

var (
	reHeyzoID        = regexp.MustCompile(`^[0-9]{4}$`)
	reHeyzoStartDate = regexp.MustCompile(`(\d{4})年(\d{1,2})月(\d{1,2})日`)
)

type HeyzoSite struct{}

func NewHeyzoSite() *HeyzoSite { return &HeyzoSite{} }

func (s *HeyzoSite) Name() string            { return scraper.SiteHeyzo }
func (s *HeyzoSite) DisplayName() string     { return "HEYZO" }
func (s *HeyzoSite) DefaultBaseURL() string  { return "https://www.heyzo.com" }
func (s *HeyzoSite) SameOriginReferer() bool { return false }

func (s *HeyzoSite) ProbeSpec(baseURL string, _ string) (string, map[string]string, string) {
	return baseURL + "/movie/0001", map[string]string{
		"Accept": "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
	}, ""
}

func (s *HeyzoSite) Fetch(ctx context.Context, client scraper.HTTPClient, number string, opts scraper.FetchOptions) (*scraper.RawMetadata, error) {
	prefix, suffix, ok := strings.Cut(strings.TrimSpace(number), "-")
	if !ok || !strings.EqualFold(prefix, "heyzo") || !reHeyzoID.MatchString(suffix) {
		return nil, scraper.ErrNotFound
	}
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = s.DefaultBaseURL()
	}
	cookies := scraper.ParseCookieString(opts.Cookie)
	headers := map[string]string{
		"Accept": "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
	}
	detailURL := fmt.Sprintf("%s/movie/%s", baseURL, suffix)

	resp, err := client.Get(ctx, detailURL, headers, cookies)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == 404 {
		return nil, scraper.ErrNotFound
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("heyzo HTTP %d", resp.StatusCode)
	}

	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(resp.Body))
	if err != nil {
		return nil, fmt.Errorf("parse heyzo: %w", err)
	}

	title, _ := doc.Find(`meta[property="og:title"]`).Attr("content")
	title = scraper.CleanText(title)
	if title == "" {
		title = scraper.CleanText(doc.Find("title").First().Text())
	}
	if idx := strings.LastIndex(title, " | "); idx > 0 {
		title = strings.TrimSpace(title[:idx])
	}
	cover, _ := doc.Find(`meta[property="og:image"]`).Attr("content")
	cover = strings.TrimSpace(cover)
	if title == "" || cover == "" {
		return nil, scraper.ErrNotFound
	}

	rm := &scraper.RawMetadata{
		Site:      s.Name(),
		Number:    "HEYZO-" + suffix,
		Title:     title,
		Studio:    "HEYZO",
		ThumbURLs: []string{cover},
		SourceURL: detailURL,
	}

	if desc, ok := doc.Find(`meta[property="og:description"]`).Attr("content"); ok {
		rm.Plot = scraper.CleanText(desc)
	}
	if vid, ok := doc.Find(`meta[property="og:video"]`).Attr("content"); ok && strings.TrimSpace(vid) != "" {
		rm.TrailerURLs = []string{strings.TrimSpace(vid)}
	}

	doc.Find("span").Each(func(_ int, sp *goquery.Selection) {
		label := scraper.CleanText(sp.Text())
		switch label {
		case "出演":
			sp.Next().Find("a").Each(func(_ int, a *goquery.Selection) {
				if name := scraper.CleanText(a.Text()); name != "" {
					rm.Actors = append(rm.Actors, scraper.RawActor{Name: name})
				}
			})
		case "シリーズ":
			if rm.Series == "" {
				rm.Series = scraper.CleanText(sp.NextFiltered("a").First().Text())
			}
		case "タグ":
			sp.Next().Find("a").Each(func(_ int, a *goquery.Selection) {
				if tag := scraper.CleanText(a.Text()); tag != "" {
					rm.Tags = append(rm.Tags, tag)
				}
			})
		case "配信日", "配信期間":
			if rm.ReleaseDate == "" {
				parentText := sp.Parent().Text()
				if dm := reHeyzoStartDate.FindStringSubmatch(parentText); len(dm) == 4 {
					y, _ := strconv.Atoi(dm[1])
					mo, _ := strconv.Atoi(dm[2])
					d, _ := strconv.Atoi(dm[3])
					rm.ReleaseDate = fmt.Sprintf("%04d-%02d-%02d", y, mo, d)
				}
			}
		}
	})

	if idx := strings.Index(cover, "/images/"); idx > 0 {
		base := cover[:idx]
		reThumb := regexp.MustCompile(`gallery/thumbnail_(\d{3})\.jpg`)
		normalized := strings.ReplaceAll(strings.ReplaceAll(string(resp.Body), "%2F", "/"), "%2f", "/")
		seen := map[string]struct{}{}
		var indices []string
		for _, mm := range reThumb.FindAllStringSubmatch(normalized, -1) {
			if _, dup := seen[mm[1]]; !dup {
				seen[mm[1]] = struct{}{}
				indices = append(indices, mm[1])
			}
		}
		sort.Strings(indices)
		for _, id := range indices {
			rm.Extrafanart = append(rm.Extrafanart, fmt.Sprintf("%s/gallery/%s.jpg", base, id))
		}
	}

	return rm, nil
}
