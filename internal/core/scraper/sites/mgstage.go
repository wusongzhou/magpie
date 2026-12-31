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
	reMGStageDetailPath = regexp.MustCompile(`/product/product_detail/([^/]+)/`)
	reMGStageTailDigits = regexp.MustCompile(`(\d+)\s*$`)
	reMGStageInt        = regexp.MustCompile(`(\d+)`)
)

type MGStageSite struct{}

func NewMGStageSite() *MGStageSite { return &MGStageSite{} }

func (s *MGStageSite) Name() string            { return scraper.SiteMGStage }
func (s *MGStageSite) DisplayName() string     { return "MGStage" }
func (s *MGStageSite) DefaultBaseURL() string  { return "https://www.mgstage.com" }
func (s *MGStageSite) SameOriginReferer() bool { return false }

func mgstagePosterFromCover(cover string) string {
	idx := strings.LastIndex(cover, "/")
	if idx <= 0 {
		return ""
	}
	dir := cover[:idx]
	file := cover[idx+1:]
	if !strings.HasPrefix(file, "pb_e_") {
		return ""
	}
	return dir + "/pf_e_" + strings.TrimPrefix(file, "pb_e_")
}

func (s *MGStageSite) Fetch(ctx context.Context, client scraper.HTTPClient, number string, opts scraper.FetchOptions) (*scraper.RawMetadata, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = s.DefaultBaseURL()
	}
	cookies := scraper.ParseCookieString(opts.Cookie)
	if _, ok := cookies["adc"]; !ok {
		cookies["adc"] = "1"
	}

	var detailURL string
	var detailBody []byte

	// Try direct detail URL and keyword search for each number variant.
	for _, variant := range parsing.NumberVariants(number) {
		directURL := fmt.Sprintf("%s/product/product_detail/%s/", baseURL, strings.ToUpper(variant))
		if resp, err := client.Get(ctx, directURL, nil, cookies); err == nil && resp.StatusCode == 200 {
			if doc, pErr := goquery.NewDocumentFromReader(bytes.NewReader(resp.Body)); pErr == nil {
				if scraper.CleanText(doc.Find("#center_column > div:first-child h1, #center_column h1").First().Text()) != "" {
					detailURL = directURL
					detailBody = resp.Body
					break
				}
			}
		}
		if hit := s.searchKeyword(ctx, client, baseURL, variant, number, cookies); hit != "" {
			detailURL = hit
			break
		}
	}

	// Tail-digits fallback when MGStage prepends an unknown series prefix (e.g. 529STCV-605 vs STCV-605).
	if detailURL == "" {
		if m := reMGStageTailDigits.FindStringSubmatch(number); len(m) == 2 && m[1] != strings.TrimSpace(number) {
			detailURL = s.searchKeyword(ctx, client, baseURL, m[1], number, cookies)
		}
	}
	if detailURL == "" {
		return nil, scraper.ErrNotFound
	}

	if len(detailBody) == 0 {
		resp, err := client.Get(ctx, detailURL, nil, cookies)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == 404 {
			return nil, scraper.ErrNotFound
		}
		if resp.StatusCode >= 400 {
			return nil, fmt.Errorf("mgstage detail HTTP %d", resp.StatusCode)
		}
		detailBody = resp.Body
	}

	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(detailBody))
	if err != nil {
		return nil, fmt.Errorf("parse mgstage detail: %w", err)
	}

	title := scraper.CleanText(doc.Find("#center_column > div:first-child h1, #center_column h1").First().Text())
	if title == "" {
		return nil, scraper.ErrNotFound
	}

	num := strings.ToUpper(strings.TrimSpace(number))
	if m := reMGStageDetailPath.FindStringSubmatch(detailURL); len(m) == 2 {
		num = m[1]
	}

	rm := &scraper.RawMetadata{
		Site:      s.Name(),
		Number:    num,
		Title:     title,
		SourceURL: detailURL,
	}

	var rawActors []string
	doc.Find("table tr").Each(func(_ int, tr *goquery.Selection) {
		label := scraper.CleanText(tr.Find("th").First().Text())
		td := tr.Find("td").First()
		switch {
		case strings.Contains(label, "ジャンル"):
			td.Find("a").Each(func(_ int, a *goquery.Selection) {
				if tag := scraper.CleanText(a.Text()); tag != "" {
					rm.Tags = append(rm.Tags, tag)
				}
			})
		case strings.Contains(label, "出演"):
			td.Find("a").Each(func(_ int, a *goquery.Selection) {
				if name := scraper.CleanText(a.Text()); name != "" {
					rawActors = append(rawActors, name)
				}
			})
		case strings.Contains(label, "メーカー"):
			rm.Studio = scraper.CleanText(td.Find("a").First().Text())
		case strings.Contains(label, "レーベル"):
			rm.Publisher = scraper.CleanText(td.Find("a").First().Text())
		case strings.Contains(label, "シリーズ"):
			rm.Series = scraper.CleanText(td.Find("a").First().Text())
		case strings.Contains(label, "収録時間"):
			if m := reMGStageInt.FindStringSubmatch(td.Text()); len(m) == 2 {
				rm.Runtime, _ = strconv.Atoi(m[1])
			}
		case strings.Contains(label, "配信開始日"):
			rm.ReleaseDate = strings.ReplaceAll(scraper.CleanText(td.Text()), "/", "-")
		}
	})

	isAmateur := false
	for _, tag := range rm.Tags {
		if strings.Contains(tag, "素人") {
			isAmateur = true
			break
		}
	}
	if !isAmateur {
		for _, a := range rawActors {
			rm.Actors = append(rm.Actors, scraper.RawActor{Name: a})
		}
	}

	cover, _ := doc.Find("a#EnlargeImage").Attr("href")
	if strings.TrimSpace(cover) == "" {
		cover, _ = doc.Find("img.enlarge_image").Attr("src")
	}
	cover = strings.TrimSpace(cover)
	if cover != "" {
		cover = scraper.ResolveURL(baseURL, cover)
		rm.ThumbURLs = []string{cover}
		if poster := mgstagePosterFromCover(cover); poster != "" {
			rm.PosterURLs = []string{poster}
		}
	}

	doc.Find("dl#sample-photo li a").Each(func(_ int, a *goquery.Selection) {
		if href, ok := a.Attr("href"); ok && strings.TrimSpace(href) != "" {
			rm.Extrafanart = append(rm.Extrafanart, scraper.ResolveURL(baseURL, href))
		}
	})

	var plotLines []string
	doc.Find("dl#introduction dd p").Each(func(_ int, p *goquery.Selection) {
		if p.HasClass("more") {
			return
		}
		if line := scraper.CleanText(p.Text()); line != "" {
			plotLines = append(plotLines, line)
		}
	})
	if len(plotLines) > 0 {
		rm.Plot = strings.Join(plotLines, "\n")
	}

	return rm, nil
}

func (s *MGStageSite) searchKeyword(ctx context.Context, client scraper.HTTPClient, baseURL, keyword, queryNumber string, cookies map[string]string) string {
	searchURL := fmt.Sprintf("%s/search/cSearch.php?search_word=%s", baseURL, url.QueryEscape(keyword))
	resp, err := client.Get(ctx, searchURL, nil, cookies)
	if err != nil || resp.StatusCode >= 400 {
		return ""
	}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(resp.Body))
	if err != nil {
		return ""
	}
	type cand struct {
		url    string
		number string
	}
	var cands []cand
	var numbers []string
	seen := map[string]struct{}{}
	doc.Find(`a[href*="/product/product_detail/"]`).Each(func(_ int, a *goquery.Selection) {
		href, _ := a.Attr("href")
		full := scraper.ResolveURL(baseURL, href)
		m := reMGStageDetailPath.FindStringSubmatch(full)
		if len(m) != 2 {
			return
		}
		if _, dup := seen[full]; dup {
			return
		}
		seen[full] = struct{}{}
		cands = append(cands, cand{url: full, number: m[1]})
		numbers = append(numbers, m[1])
	})
	idx := parsing.SelectNumberIndex(numbers, queryNumber)
	if idx < 0 {
		return ""
	}
	return cands[idx].url
}
