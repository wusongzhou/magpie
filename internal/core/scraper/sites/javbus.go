package sites

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"magpie/internal/core/parsing"
	"magpie/internal/core/scraper"
)

var (
	reJavBusCover   = regexp.MustCompile(`/(pics|imgs)/cover/([^/]+?)(?:_b)?\.jpg$`)
	reJavBusRuntime = regexp.MustCompile(`(\d+)`)
)

var javBusPosterRoots = map[string]string{
	"pics": "/pics/thumb/",
	"imgs": "/imgs/thumbs/",
}

// PosterURLFor derives the vertical poster URL from a JavBus cover URL.
// Censored (/pics/) and uncensored (/imgs/) use distinct roots; never cross roots.
func PosterURLFor(baseURL, cover string) string {
	path := cover
	if idx := strings.IndexByte(path, '?'); idx >= 0 {
		path = path[:idx]
	}
	m := reJavBusCover.FindStringSubmatch(path)
	if len(m) != 3 {
		return ""
	}
	rootPrefix, ok := javBusPosterRoots[m[1]]
	if !ok {
		return ""
	}
	return scraper.ResolveURL(baseURL, rootPrefix+m[2]+".jpg")
}

type JavBusSite struct{}

func NewJavBusSite() *JavBusSite {
	return &JavBusSite{}
}

func (s *JavBusSite) Name() string            { return scraper.SiteJavBus }
func (s *JavBusSite) DisplayName() string     { return "JavBus" }
func (s *JavBusSite) DefaultBaseURL() string  { return "https://www.javbus.com" }
func (s *JavBusSite) SameOriginReferer() bool { return true }

func (s *JavBusSite) Fetch(ctx context.Context, client scraper.HTTPClient, number string, opts scraper.FetchOptions) (*scraper.RawMetadata, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = s.DefaultBaseURL()
	}

	headers := map[string]string{
		"Accept-Language": "zh-CN,zh;q=0.9,en;q=0.8",
	}
	cookies := map[string]string{"dv": "1"}
	for k, v := range scraper.ParseCookieString(opts.Cookie) {
		cookies[k] = v
	}

	var lastErr error
	for _, variant := range parsing.NumberVariants(number) {
		// 1. Direct detail URL hit.
		directURL := fmt.Sprintf("%s/%s", baseURL, variant)
		resp, err := client.Get(ctx, directURL, headers, cookies)
		if err == nil && resp.StatusCode == 200 {
			if meta, ok := s.parseDetail(resp.Body, baseURL, directURL); ok {
				return meta, nil
			}
		} else if err != nil {
			lastErr = err
		}

		// 2. Search fallback.
		searchURL := fmt.Sprintf("%s/search/%s&type=&parent=ce", baseURL, variant)
		sResp, err := client.Get(ctx, searchURL, headers, cookies)
		if err != nil {
			lastErr = err
			continue
		}
		if sResp.StatusCode == 404 {
			continue
		}
		if sResp.StatusCode >= 400 {
			lastErr = fmt.Errorf("javbus search HTTP %d", sResp.StatusCode)
			continue
		}

		detailURL := s.findSearchMatch(sResp.Body, baseURL, number)
		if detailURL == "" {
			continue
		}

		dResp, err := client.Get(ctx, detailURL, headers, cookies)
		if err != nil {
			lastErr = err
			continue
		}
		if dResp.StatusCode == 200 {
			if meta, ok := s.parseDetail(dResp.Body, baseURL, detailURL); ok {
				return meta, nil
			}
		}
	}

	if lastErr != nil {
		return nil, lastErr
	}
	return nil, scraper.ErrNotFound
}

func (s *JavBusSite) findSearchMatch(body []byte, baseURL string, queryNumber string) string {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return ""
	}
	type candidate struct {
		url    string
		number string
	}
	var cands []candidate
	var numbers []string
	doc.Find("a.movie-box").Each(func(_ int, sel *goquery.Selection) {
		href, exists := sel.Attr("href")
		if !exists || strings.TrimSpace(href) == "" {
			return
		}
		found := scraper.CleanText(sel.Find("div.photo-info date").First().Text())
		if found == "" {
			return
		}
		cands = append(cands, candidate{
			url:    scraper.ResolveURL(baseURL, href),
			number: found,
		})
		numbers = append(numbers, found)
	})
	idx := parsing.SelectNumberIndex(numbers, queryNumber)
	if idx < 0 {
		return ""
	}
	return cands[idx].url
}

func (s *JavBusSite) parseDetail(body []byte, baseURL, pageURL string) (*scraper.RawMetadata, bool) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, false
	}

	title := scraper.CleanText(doc.Find("h3").First().Text())
	if title == "" {
		return nil, false
	}

	var number, releaseDate, runtimeRaw string
	doc.Find("span.header").Each(func(_ int, sel *goquery.Selection) {
		label := scraper.CleanText(sel.Text())
		switch {
		case strings.Contains(label, "識別碼:"):
			number = scraper.CleanText(sel.Next().Text())
		case strings.Contains(label, "發行日期:"):
			parentText := scraper.CleanText(sel.Parent().Text())
			releaseDate = strings.TrimSpace(strings.TrimPrefix(parentText, label))
		case strings.Contains(label, "長度:"):
			parentText := scraper.CleanText(sel.Parent().Text())
			runtimeRaw = strings.TrimSpace(strings.TrimPrefix(parentText, label))
		}
	})
	if number == "" {
		return nil, false
	}

	var runtime int
	if m := reJavBusRuntime.FindStringSubmatch(runtimeRaw); len(m) == 2 {
		runtime, _ = strconv.Atoi(m[1])
	}

	studio := scraper.CleanText(doc.Find(`a[href*="/studio/"]`).First().Text())
	publisher := scraper.CleanText(doc.Find(`a[href*="/label/"]`).First().Text())
	director := scraper.CleanText(doc.Find(`a[href*="/director/"]`).First().Text())
	series := scraper.CleanText(doc.Find(`a[href*="/series/"]`).First().Text())

	var actors []scraper.RawActor
	doc.Find("div.star-name a").Each(func(_ int, sel *goquery.Selection) {
		if name := scraper.CleanText(sel.Text()); name != "" {
			var imgURL string
			if src, ok := sel.Closest("div.star-box, li").Find("img").First().Attr("src"); ok {
				src = strings.TrimSpace(src)
				if src != "" && !strings.Contains(strings.ToLower(src), "nowprinting") {
					imgURL = scraper.ResolveURL(pageURL, src)
				}
			}
			actors = append(actors, scraper.RawActor{Name: name, Gender: "unknown", ImageURL: imgURL})
		}
	})

	var tags []string
	doc.Find(`span.genre label a[href*="/genre/"]`).Each(func(_ int, sel *goquery.Selection) {
		if tag := scraper.CleanText(sel.Text()); tag != "" {
			tags = append(tags, tag)
		}
	})

	coverHref, _ := doc.Find("a.bigImage").First().Attr("href")
	var thumbURLs []string
	if coverHref != "" {
		thumbURLs = []string{scraper.ResolveURL(pageURL, coverHref)}
	}
	var posterURLs []string
	if poster := PosterURLFor(baseURL, coverHref); poster != "" {
		posterURLs = []string{poster}
	}

	var extrafanart []string
	doc.Find("#sample-waterfall a").Each(func(_ int, sel *goquery.Selection) {
		if href, ok := sel.Attr("href"); ok && strings.TrimSpace(href) != "" {
			extrafanart = append(extrafanart, scraper.ResolveURL(pageURL, href))
		}
	})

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
		PosterURLs:  posterURLs,
		ThumbURLs:   thumbURLs,
		Extrafanart: extrafanart,
		SourceURL:   pageURL,
	}, true
}
