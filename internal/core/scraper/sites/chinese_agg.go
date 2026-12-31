package sites

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"magpie/internal/core/parsing"
	"magpie/internal/core/scraper"
)

// --- Airav ---

type AiravSite struct{}

func NewAiravSite() *AiravSite { return &AiravSite{} }

func (s *AiravSite) Name() string            { return scraper.SiteAirav }
func (s *AiravSite) DisplayName() string     { return "Airav" }
func (s *AiravSite) DefaultBaseURL() string  { return "https://airav.io" }
func (s *AiravSite) SameOriginReferer() bool { return false }

func leadingToken(s string) string {
	fields := strings.Fields(strings.TrimSpace(s))
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

func (s *AiravSite) Fetch(ctx context.Context, client scraper.HTTPClient, number string, opts scraper.FetchOptions) (*scraper.RawMetadata, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = s.DefaultBaseURL()
	}
	cookies := scraper.ParseCookieString(opts.Cookie)

	terms := []string{strings.TrimSpace(number)}
	if digits := fc2CleanDigits(number); digits != "" {
		terms = append([]string{"FC2-PPV-" + digits}, terms...)
	}

	var detailURL string
	seenTerm := map[string]struct{}{}
	for _, term := range terms {
		if _, dup := seenTerm[term]; dup || term == "" {
			continue
		}
		seenTerm[term] = struct{}{}
		searchURL := fmt.Sprintf("%s/search_result?kw=%s", baseURL, url.QueryEscape(term))
		resp, err := client.Get(ctx, searchURL, nil, cookies)
		if err != nil || resp.StatusCode >= 400 {
			continue
		}
		doc, err := goquery.NewDocumentFromReader(bytes.NewReader(resp.Body))
		if err != nil {
			continue
		}
		doc.Find("div.oneVideo").EachWithBreak(func(_ int, sel *goquery.Selection) bool {
			href, _ := sel.Find("a").First().Attr("href")
			title := scraper.CleanText(sel.Find("h5").First().Text())
			tok := leadingToken(title)
			if href != "" && parsing.SelectNumberIndex([]string{tok}, number) >= 0 {
				detailURL = scraper.ResolveURL(baseURL, href)
				return false
			}
			return true
		})
		if detailURL != "" {
			break
		}
	}
	if detailURL == "" {
		return nil, scraper.ErrNotFound
	}

	resp, err := client.Get(ctx, detailURL, nil, cookies)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("airav detail HTTP %d", resp.StatusCode)
	}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(resp.Body))
	if err != nil {
		return nil, fmt.Errorf("parse airav detail: %w", err)
	}

	foundNum := ""
	doc.Find("li").EachWithBreak(func(_ int, li *goquery.Selection) bool {
		if strings.Contains(li.Text(), "番") {
			if span := scraper.CleanText(li.Find("span").First().Text()); span != "" {
				foundNum = span
				return false
			}
		}
		return true
	})
	heading := scraper.CleanText(doc.Find("div.video-title h1").First().Text())
	if foundNum == "" || heading == "" {
		return nil, scraper.ErrNotFound
	}

	title := heading
	tok := leadingToken(heading)
	if parsing.SelectNumberIndex([]string{tok}, foundNum) >= 0 {
		title = strings.TrimSpace(heading[len(tok):])
	}

	rm := &scraper.RawMetadata{
		Site:      s.Name(),
		Number:    foundNum,
		Title:     title,
		Studio:    scraper.CleanText(doc.Find(`a[href*="tag?fid="]`).First().Text()),
		Plot:      scraper.CleanText(doc.Find("div.video-info p").First().Text()),
		SourceURL: detailURL,
	}
	if cover, ok := doc.Find(`meta[property="og:image"]`).Attr("content"); ok && strings.TrimSpace(cover) != "" {
		rm.ThumbURLs = []string{scraper.ResolveURL(baseURL, cover)}
	}
	doc.Find(`a[href*="actor?id="]`).Each(func(_ int, a *goquery.Selection) {
		if name := scraper.CleanText(a.Text()); name != "" {
			rm.Actors = append(rm.Actors, scraper.RawActor{Name: name})
		}
	})
	doc.Find(`a[href*="tag?tid="]`).Each(func(_ int, a *goquery.Selection) {
		if tag := scraper.CleanText(a.Text()); tag != "" {
			rm.Tags = append(rm.Tags, tag)
		}
	})
	doc.Find("div.video-item i.fa-clock").First().Parent().Each(func(_ int, p *goquery.Selection) {
		rm.ReleaseDate = scraper.CleanText(p.Text())
	})
	return rm, nil
}

// --- IQQTV ---

var (
	iqqtvExcluded   = []string{"克破", "无码破解", "無碼破解", "无码流出", "無碼流出"}
	reIqqtvLander   = regexp.MustCompile(`window\.location\.href\s*=\s*"/lander`)
	reIqqtvVTT      = regexp.MustCompile(`all_vtt\s*:\s*"[^"]*-(\d+)\.vtt"`)
	reIqqtvPlotPref = regexp.MustCompile(`^(?:简介|簡介|Overview)\s*[:：]\s*`)
	reIqqtvLangPref = regexp.MustCompile(`^/(cn|jp|en)/`)
)

type IqqtvSite struct{}

func NewIqqtvSite() *IqqtvSite { return &IqqtvSite{} }

func (s *IqqtvSite) Name() string            { return scraper.SiteIqqtv }
func (s *IqqtvSite) DisplayName() string     { return "IQQTV" }
func (s *IqqtvSite) DefaultBaseURL() string  { return "https://iqqbl.com" }
func (s *IqqtvSite) SameOriginReferer() bool { return false }

func hasExcludedKeyword(s string) bool {
	for _, kw := range iqqtvExcluded {
		if strings.Contains(s, kw) {
			return true
		}
	}
	return false
}

func (s *IqqtvSite) Fetch(ctx context.Context, client scraper.HTTPClient, number string, opts scraper.FetchOptions) (*scraper.RawMetadata, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = s.DefaultBaseURL()
	}
	cookies := scraper.ParseCookieString(opts.Cookie)
	headers := map[string]string{"Accept-Language": "zh-CN,zh;q=0.9"}

	queryNum := strings.ToUpper(strings.TrimSpace(number))
	searchURL := fmt.Sprintf("%s/cn/search.php?kw=%s", baseURL, url.QueryEscape(queryNum))
	resp, err := client.Get(ctx, searchURL, headers, cookies)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("iqqtv search HTTP %d", resp.StatusCode)
	}
	if reIqqtvLander.Match(resp.Body) {
		return nil, scraper.ErrBlocked
	}

	sDoc, err := goquery.NewDocumentFromReader(bytes.NewReader(resp.Body))
	if err != nil {
		return nil, fmt.Errorf("parse iqqtv search: %w", err)
	}

	detailURL := ""
	sDoc.Find("span.title a").EachWithBreak(func(_ int, a *goquery.Selection) bool {
		href, _ := a.Attr("href")
		title, _ := a.Attr("title")
		if href == "" || hasExcludedKeyword(title) {
			return true
		}
		for _, tok := range strings.Fields(title) {
			if parsing.SelectNumberIndex([]string{tok}, queryNum) >= 0 {
				path := strings.TrimLeft(reIqqtvLangPref.ReplaceAllString(href, ""), "/")
				detailURL = fmt.Sprintf("%s/cn/%s", baseURL, path)
				return false
			}
		}
		return true
	})
	if detailURL == "" {
		return nil, scraper.ErrNotFound
	}

	dResp, err := client.Get(ctx, detailURL, headers, cookies)
	if err != nil {
		return nil, err
	}
	if dResp.StatusCode >= 400 {
		return nil, fmt.Errorf("iqqtv detail HTTP %d", dResp.StatusCode)
	}
	if reIqqtvLander.Match(dResp.Body) {
		return nil, scraper.ErrBlocked
	}

	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(dResp.Body))
	if err != nil {
		return nil, fmt.Errorf("parse iqqtv detail: %w", err)
	}

	rawTitle := scraper.CleanText(doc.Find("h1.h4.b").First().Text())
	if rawTitle == "" || hasExcludedKeyword(rawTitle) {
		return nil, scraper.ErrNotFound
	}

	foundNum := scraper.CleanText(doc.Find("div.number").First().Text())
	if foundNum == "" {
		parts := strings.Fields(rawTitle)
		if len(parts) > 0 {
			foundNum = parts[len(parts)-1]
		}
	}
	titleParts := strings.Fields(rawTitle)
	if len(titleParts) > 1 && len(titleParts[len(titleParts)-1]) < 5 {
		titleParts = titleParts[:len(titleParts)-1]
	}
	if len(titleParts) > 1 {
		titleParts = titleParts[:len(titleParts)-1]
	}
	title := strings.Join(titleParts, " ")

	studio := scraper.CleanText(doc.Find(`a[href*="fac"] div[itemprop]`).First().Text())
	rm := &scraper.RawMetadata{
		Site:        s.Name(),
		Number:      foundNum,
		Title:       title,
		Studio:      studio,
		Publisher:   studio,
		Series:      scraper.CleanText(doc.Find(`a[href*="series"]`).First().Text()),
		ReleaseDate: strings.ReplaceAll(scraper.CleanText(doc.Find("div.date").First().Text()), "/", "-"),
		SourceURL:   detailURL,
	}

	doc.Find(`div.tag-info a[href*="actor"] span`).Each(func(_ int, sp *goquery.Selection) {
		if name := scraper.CleanText(sp.Text()); name != "" {
			rm.Actors = append(rm.Actors, scraper.RawActor{Name: name})
		}
	})
	doc.Find(`div.tag-info a[href*="tag"]`).Each(func(_ int, a *goquery.Selection) {
		if tag := scraper.CleanText(a.Text()); tag != "" {
			rm.Tags = append(rm.Tags, tag)
		}
	})
	if cover, ok := doc.Find(`meta[property="og:image"]`).Attr("content"); ok && strings.TrimSpace(cover) != "" {
		rm.ThumbURLs = []string{strings.TrimSpace(cover)}
	}
	doc.Find("li.vdplay01 div.cover img").Each(func(_ int, img *goquery.Selection) {
		if src, ok := img.Attr("data-src"); ok && strings.TrimSpace(src) != "" {
			rm.Extrafanart = append(rm.Extrafanart, strings.TrimSpace(src))
		}
	})
	if preview, ok := doc.Find("div#play_btn").Attr("data-preview-video-url"); ok && strings.TrimSpace(preview) != "" {
		if u, uErr := url.Parse(detailURL); uErr == nil {
			rm.TrailerURLs = []string{fmt.Sprintf("%s://%s%s", u.Scheme, u.Host, preview)}
		}
	}

	if plot := scraper.CleanText(doc.Find("div.intro p").First().Text()); plot != "" && !hasExcludedKeyword(plot) {
		rm.Plot = reIqqtvPlotPref.ReplaceAllString(plot, "")
	}

	if m := reIqqtvVTT.FindSubmatch(dResp.Body); len(m) == 2 {
		if sec, err := strconv.Atoi(string(m[1])); err == nil && sec > 0 {
			rm.Runtime = int(math.Max(1, math.Round(float64(sec)/60.0)))
		}
	}
	if rm.Runtime == 0 {
		maxEnd := 0
		doc.Find("li.vdplay01").Each(func(_ int, li *goquery.Selection) {
			if endStr, ok := li.Attr("end"); ok {
				if v, err := strconv.Atoi(endStr); err == nil && v > maxEnd {
					maxEnd = v
				}
			}
		})
		if maxEnd > 0 {
			rm.Runtime = int(math.Max(1, math.Round(float64(maxEnd)/60.0)))
		}
	}

	return rm, nil
}

// --- FreeJavBT ---

var (
	reFreeJavBTTail = regexp.MustCompile(`(?i)\s*(?:免費AV在線看|免费AV在线看|Watch for free|Смотреть онлайн)\s*$`)
	reFreeJavBTDate = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	reFreeJavBTInt  = regexp.MustCompile(`^(\d+)`)
)

type FreeJavBTSite struct{}

func NewFreeJavBTSite() *FreeJavBTSite { return &FreeJavBTSite{} }

func (s *FreeJavBTSite) Name() string            { return scraper.SiteFreeJavBT }
func (s *FreeJavBTSite) DisplayName() string     { return "FreeJavBT" }
func (s *FreeJavBTSite) DefaultBaseURL() string  { return "https://freejavbt.com" }
func (s *FreeJavBTSite) SameOriginReferer() bool { return false }

func freeJavBTNumberFromURL(raw string) string {
	p := strings.TrimRight(strings.Split(raw, "?")[0], "/")
	if idx := strings.LastIndex(p, "/"); idx >= 0 {
		p = p[idx+1:]
	}
	decoded, err := url.PathUnescape(p)
	if err != nil {
		return p
	}
	return decoded
}

func (s *FreeJavBTSite) Fetch(ctx context.Context, client scraper.HTTPClient, number string, opts scraper.FetchOptions) (*scraper.RawMetadata, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = s.DefaultBaseURL()
	}
	cookies := scraper.ParseCookieString(opts.Cookie)

	var detailURL string
	for _, variant := range parsing.NumberVariants(number) {
		searchURL := fmt.Sprintf("%s/search/%s", baseURL, url.PathEscape(variant))
		resp, err := client.Get(ctx, searchURL, nil, cookies)
		if err != nil || resp.StatusCode >= 400 {
			continue
		}
		doc, err := goquery.NewDocumentFromReader(bytes.NewReader(resp.Body))
		if err != nil {
			continue
		}
		doc.Find("div.category-page.video-list-item").EachWithBreak(func(_ int, sel *goquery.Selection) bool {
			href, _ := sel.Find("a").First().Attr("href")
			if href != "" && parsing.SelectNumberIndex([]string{freeJavBTNumberFromURL(href)}, number) >= 0 {
				detailURL = scraper.ResolveURL(baseURL, href)
				return false
			}
			return true
		})
		if detailURL != "" {
			break
		}
	}
	if detailURL == "" {
		return nil, scraper.ErrNotFound
	}

	resp, err := client.Get(ctx, detailURL, nil, cookies)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == 404 {
		return nil, scraper.ErrNotFound
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("freejavbt detail HTTP %d", resp.StatusCode)
	}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(resp.Body))
	if err != nil {
		return nil, fmt.Errorf("parse freejavbt detail: %w", err)
	}

	urlNum := freeJavBTNumberFromURL(detailURL)
	canon, _ := doc.Find(`link[rel="canonical"]`).Attr("href")
	if canon == "" {
		canon, _ = doc.Find(`meta[property="og:url"]`).Attr("content")
	}
	if canon != "" {
		pageNum := freeJavBTNumberFromURL(canon)
		if parsing.SelectNumberIndex([]string{pageNum}, urlNum) < 0 {
			return nil, scraper.ErrNotFound
		}
	}

	title := scraper.CleanText(reFreeJavBTTail.ReplaceAllString(doc.Find("h1").First().Text(), ""))
	if urlNum != "" && strings.HasPrefix(strings.ToLower(title), strings.ToLower(urlNum)) {
		title = strings.TrimSpace(title[len(urlNum):])
	}
	if title == "" {
		return nil, scraper.ErrNotFound
	}

	rm := &scraper.RawMetadata{
		Site:      s.Name(),
		Number:    urlNum,
		Title:     title,
		Director:  scraper.CleanText(doc.Find("div.director a").First().Text()),
		Series:    scraper.CleanText(doc.Find("div.series a").First().Text()),
		SourceURL: detailURL,
	}

	doc.Find("a.actress").Each(func(_ int, a *goquery.Selection) {
		if name := scraper.CleanText(a.Text()); name != "" {
			rm.Actors = append(rm.Actors, scraper.RawActor{Name: name})
		}
	})
	doc.Find("div.single-video-meta a.btn-danger").Each(func(_ int, a *goquery.Selection) {
		if tag := scraper.CleanText(a.Text()); tag != "" {
			rm.Tags = append(rm.Tags, tag)
		}
	})
	doc.Find("div.single-video-meta").Each(func(_ int, row *goquery.Selection) {
		if row.Find("a").Length() > 0 {
			return
		}
		txt := scraper.CleanText(row.Text())
		if _, after, ok := strings.Cut(txt, ":"); ok {
			txt = strings.TrimSpace(after)
		}
		if reFreeJavBTDate.MatchString(txt) && rm.ReleaseDate == "" {
			rm.ReleaseDate = txt
		} else if m := reFreeJavBTInt.FindStringSubmatch(txt); len(m) == 2 && rm.Runtime == 0 {
			rm.Runtime, _ = strconv.Atoi(m[1])
		}
	})
	if cover, ok := doc.Find(`meta[property="og:image"]`).Attr("content"); ok && strings.TrimSpace(cover) != "" {
		rm.ThumbURLs = []string{strings.TrimSpace(cover)}
	}
	doc.Find("div.preview a.tile-item").Each(func(_ int, a *goquery.Selection) {
		if href, ok := a.Attr("href"); ok && strings.TrimSpace(href) != "" {
			rm.Extrafanart = append(rm.Extrafanart, strings.TrimSpace(href))
		}
	})

	return rm, nil
}
