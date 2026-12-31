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

// --- Kin8tengoku ---

var reKin8Number = regexp.MustCompile(`(?i)^KIN8(?:TENGOKU)?[-_ ]?(\d{1,4})$`)

type Kin8Site struct{}

func NewKin8Site() *Kin8Site { return &Kin8Site{} }

func (s *Kin8Site) Name() string            { return scraper.SiteKin8 }
func (s *Kin8Site) DisplayName() string     { return "Kin8tengoku" }
func (s *Kin8Site) DefaultBaseURL() string  { return "https://www.kin8tengoku.com" }
func (s *Kin8Site) SameOriginReferer() bool { return false }

func kin8MovieID(number string) string {
	m := reKin8Number.FindStringSubmatch(strings.TrimSpace(number))
	if len(m) != 2 {
		return ""
	}
	trimmed := strings.TrimLeft(m[1], "0")
	if trimmed == "" || len(trimmed) > 4 {
		return ""
	}
	for len(trimmed) < 4 {
		trimmed = "0" + trimmed
	}
	return trimmed
}

func (s *Kin8Site) Fetch(ctx context.Context, client scraper.HTTPClient, number string, opts scraper.FetchOptions) (*scraper.RawMetadata, error) {
	movieID := kin8MovieID(number)
	if movieID == "" {
		return nil, scraper.ErrNotFound
	}
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = s.DefaultBaseURL()
	}
	cookies := scraper.ParseCookieString(opts.Cookie)
	detailURL := fmt.Sprintf("%s/movie/%s", baseURL, movieID)

	resp, err := client.Get(ctx, detailURL, nil, cookies)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == 404 {
		return nil, scraper.ErrNotFound
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("kin8 HTTP %d", resp.StatusCode)
	}

	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(resp.Body))
	if err != nil {
		return nil, fmt.Errorf("parse kin8: %w", err)
	}

	title, _ := doc.Find(`meta[property="og:title"]`).Attr("content")
	if strings.TrimSpace(title) == "" {
		title = doc.Find("title").First().Text()
	}
	if idx := strings.Index(title, "|"); idx >= 0 {
		title = title[:idx]
	}
	title = scraper.CleanText(title)
	if title == "" {
		return nil, scraper.ErrNotFound
	}

	rm := &scraper.RawMetadata{
		Site:      s.Name(),
		Number:    "KIN8-" + movieID,
		Title:     title,
		Studio:    "Kin8tengoku",
		SourceURL: detailURL,
	}

	if cover, ok := doc.Find(`meta[property="og:image"]`).Attr("content"); ok && strings.TrimSpace(cover) != "" {
		rm.ThumbURLs = []string{ensureHTTPS(cover)}
	}
	doc.Find(`div[class^="Movie_Detail_actor_"] a`).Each(func(_ int, a *goquery.Selection) {
		if name := scraper.CleanText(a.Text()); name != "" {
			rm.Actors = append(rm.Actors, scraper.RawActor{Name: name})
		}
	})
	doc.Find(`div[class*="Movie_Detail_actor-type"] a`).Each(func(_ int, a *goquery.Selection) {
		if tag := scraper.CleanText(a.Text()); tag != "" {
			rm.Tags = append(rm.Tags, tag)
		}
	})

	return rm, nil
}

// --- FC2Club ---

type FC2ClubSite struct{}

func NewFC2ClubSite() *FC2ClubSite { return &FC2ClubSite{} }

func (s *FC2ClubSite) Name() string            { return scraper.SiteFC2Club }
func (s *FC2ClubSite) DisplayName() string     { return "FC2Club" }
func (s *FC2ClubSite) DefaultBaseURL() string  { return "https://fc2club.top" }
func (s *FC2ClubSite) SameOriginReferer() bool { return false }

func (s *FC2ClubSite) Fetch(ctx context.Context, client scraper.HTTPClient, number string, opts scraper.FetchOptions) (*scraper.RawMetadata, error) {
	digits := fc2CleanDigits(number)
	if digits == "" {
		return nil, scraper.ErrNotFound
	}
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = s.DefaultBaseURL()
	}
	cookies := scraper.ParseCookieString(opts.Cookie)
	detailURL := fmt.Sprintf("%s/html/FC2-%s.html", baseURL, digits)

	resp, err := client.Get(ctx, detailURL, nil, cookies)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == 404 {
		return nil, scraper.ErrNotFound
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("fc2club HTTP %d", resp.StatusCode)
	}

	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(resp.Body))
	if err != nil {
		return nil, fmt.Errorf("parse fc2club: %w", err)
	}

	topGrid := doc.Find("div.show-top-grids").First()
	if topGrid.Length() == 0 {
		return nil, scraper.ErrNotFound
	}

	title := scraper.CleanText(topGrid.Find("h3").First().Text())
	if title == "" {
		return nil, scraper.ErrNotFound
	}

	rm := &scraper.RawMetadata{
		Site:      s.Name(),
		Number:    "FC2-PPV-" + digits,
		Title:     title,
		SourceURL: detailURL,
	}

	doc.Find("ul.slides h5.title").Each(func(_ int, sel *goquery.Selection) {
		if name := scraper.CleanText(sel.Text()); name != "" {
			rm.Actors = append(rm.Actors, scraper.RawActor{Name: name})
		}
	})
	if cover, ok := topGrid.Find("img").First().Attr("src"); ok && strings.TrimSpace(cover) != "" {
		rm.ThumbURLs = []string{ensureHTTPS(scraper.ResolveURL(baseURL, cover))}
	}
	doc.Find(`a[href*="/tag/"]`).Each(func(_ int, a *goquery.Selection) {
		if tag := scraper.CleanText(a.Text()); tag != "" {
			rm.Tags = append(rm.Tags, tag)
		}
	})
	doc.Find("p").EachWithBreak(func(_ int, p *goquery.Selection) bool {
		txt := p.Text()
		if strings.Contains(txt, "日期") {
			if m := reFC2AnyDate.FindStringSubmatch(txt); len(m) == 2 {
				rm.ReleaseDate = strings.ReplaceAll(m[1], "/", "-")
				return false
			}
		}
		return true
	})

	return rm, nil
}

// --- XCity ---

var reXCityInt = regexp.MustCompile(`(\d+)`)

type XCitySite struct{}

func NewXCitySite() *XCitySite { return &XCitySite{} }

func (s *XCitySite) Name() string            { return scraper.SiteXCity }
func (s *XCitySite) DisplayName() string     { return "XCity" }
func (s *XCitySite) DefaultBaseURL() string  { return "https://xcity.jp" }
func (s *XCitySite) SameOriginReferer() bool { return false }

func (s *XCitySite) ProbeSpec(baseURL string, _ string) (string, map[string]string, string) {
	return baseURL + "/main/", nil, ""
}

func (s *XCitySite) Fetch(ctx context.Context, client scraper.HTTPClient, number string, opts scraper.FetchOptions) (*scraper.RawMetadata, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = s.DefaultBaseURL()
	}
	cookies := scraper.ParseCookieString(opts.Cookie)
	headers := map[string]string{
		"Referer": baseURL + "/main/",
	}

	compact := strings.ReplaceAll(strings.TrimSpace(number), "-", "")
	searchURL := fmt.Sprintf("%s/result_published/?q=%s&num=30", baseURL, url.QueryEscape(compact))
	resp, err := client.Get(ctx, searchURL, headers, cookies)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("xcity search HTTP %d", resp.StatusCode)
	}

	sDoc, err := goquery.NewDocumentFromReader(bytes.NewReader(resp.Body))
	if err != nil {
		return nil, fmt.Errorf("parse xcity search: %w", err)
	}

	seen := map[string]struct{}{}
	var candidates []string
	sDoc.Find(`table.resultList a[href*="/avod/detail/"]`).Each(func(_ int, a *goquery.Selection) {
		if len(candidates) >= 3 {
			return
		}
		href, _ := a.Attr("href")
		href = strings.TrimSpace(href)
		if href == "" {
			return
		}
		full := scraper.ResolveURL(baseURL, href)
		if _, dup := seen[full]; !dup {
			seen[full] = struct{}{}
			candidates = append(candidates, full)
		}
	})

	var detailDoc *goquery.Document
	var detailURL string
	for _, cand := range candidates {
		dResp, dErr := client.Get(ctx, cand, headers, cookies)
		if dErr != nil || dResp.StatusCode >= 400 {
			continue
		}
		doc, pErr := goquery.NewDocumentFromReader(bytes.NewReader(dResp.Body))
		if pErr != nil {
			continue
		}
		hinban := scraper.CleanText(doc.Find("span#hinban").First().Text())
		if hinban != "" && parsing.SelectNumberIndex([]string{hinban}, number) >= 0 {
			detailDoc = doc
			detailURL = cand
			break
		}
	}
	if detailDoc == nil {
		return nil, scraper.ErrNotFound
	}

	title := scraper.CleanText(detailDoc.Find("span#program_detail_title").First().Text())
	foundNum := scraper.CleanText(detailDoc.Find("span#hinban").First().Text())
	if title == "" || foundNum == "" {
		return nil, scraper.ErrNotFound
	}

	rm := &scraper.RawMetadata{
		Site:      s.Name(),
		Number:    foundNum,
		Title:     title,
		Studio:    scraper.CleanText(detailDoc.Find("span#program_detail_maker_name").First().Text()),
		Publisher: scraper.CleanText(detailDoc.Find("span#program_detail_label_name").First().Text()),
		Plot:      scraper.CleanText(detailDoc.Find("p.lead").First().Text()),
		SourceURL: detailURL,
	}

	detailDoc.Find("li").Each(func(_ int, li *goquery.Selection) {
		label := scraper.CleanText(li.Find("span").First().Text())
		switch label {
		case "出演":
			li.Find(`a[href*="/idol/detail/"]`).Each(func(_ int, a *goquery.Selection) {
				if name := scraper.CleanText(a.Text()); name != "" {
					rm.Actors = append(rm.Actors, scraper.RawActor{Name: name})
				}
			})
		case "ジャンル":
			li.Find(`a[href*="/avod/genre/"]`).Each(func(_ int, a *goquery.Selection) {
				if tag := scraper.CleanText(a.Text()); tag != "" {
					rm.Tags = append(rm.Tags, tag)
				}
			})
		case "シリーズ":
			if rm.Series == "" {
				rm.Series = scraper.CleanText(li.Find("a").First().Text())
			}
		case "発売日":
			if rm.ReleaseDate == "" {
				clone := li.Clone()
				clone.Find("span").Remove()
				rm.ReleaseDate = strings.ReplaceAll(scraper.CleanText(clone.Text()), "/", "-")
			}
		case "収録時間":
			if rm.Runtime == 0 {
				clone := li.Clone()
				clone.Find("span").Remove()
				if m := reXCityInt.FindStringSubmatch(clone.Text()); len(m) == 2 {
					rm.Runtime, _ = strconv.Atoi(m[1])
				}
			}
		}
	})

	if cover, ok := detailDoc.Find(`div.photo a[href*="/package-b/"]`).First().Attr("href"); ok && strings.TrimSpace(cover) != "" {
		rm.ThumbURLs = []string{ensureHTTPS(strings.TrimSpace(cover))}
	}
	if poster, ok := detailDoc.Find("div.photo img").First().Attr("src"); ok && strings.TrimSpace(poster) != "" {
		rm.PosterURLs = []string{ensureHTTPS(strings.TrimSpace(poster))}
	}
	detailDoc.Find(`div#sample_images a[href*="/scene/"]`).Each(func(_ int, a *goquery.Selection) {
		if href, ok := a.Attr("href"); ok && strings.TrimSpace(href) != "" {
			full := ensureHTTPS(strings.TrimSpace(href))
			full = strings.ReplaceAll(full, "/scene/small/", "/scene/large/")
			rm.Extrafanart = append(rm.Extrafanart, full)
		}
	})

	return rm, nil
}
