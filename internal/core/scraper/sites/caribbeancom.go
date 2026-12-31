package sites

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"magpie/internal/core/scraper"
)

var (
	reCaribNumber     = regexp.MustCompile(`^\d{6}-\d{3}$`)
	reCaribPageNumber = regexp.MustCompile(`movie_id['"]?\s*:\s*['"]([0-9]{6}-[0-9]{3})['"]`)
	reCaribDuration   = regexp.MustCompile(`T(?:(\d+)H)?(?:(\d+)M)?`)
	reCaribSamples    = []*regexp.Regexp{
		regexp.MustCompile(`"sample_aff_flash_url":"([^"]+)"`),
		regexp.MustCompile(`"sample_flash_url":"([^"]+)"`),
		regexp.MustCompile(`"sample_m_flash_url":"([^"]+)"`),
	}
)

type CaribbeanComSite struct{}

func NewCaribbeanComSite() *CaribbeanComSite { return &CaribbeanComSite{} }

func (s *CaribbeanComSite) Name() string            { return scraper.SiteCaribbeanCom }
func (s *CaribbeanComSite) DisplayName() string     { return "Caribbeancom" }
func (s *CaribbeanComSite) DefaultBaseURL() string  { return "https://www.caribbeancom.com" }
func (s *CaribbeanComSite) SameOriginReferer() bool { return false }

func (s *CaribbeanComSite) ProbeSpec(baseURL string, _ string) (string, map[string]string, string) {
	return baseURL + "/index2.htm", nil, ""
}

func (s *CaribbeanComSite) Fetch(ctx context.Context, client scraper.HTTPClient, number string, opts scraper.FetchOptions) (*scraper.RawMetadata, error) {
	val := strings.TrimSpace(number)
	if !reCaribNumber.MatchString(val) {
		return nil, scraper.ErrNotFound
	}
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = s.DefaultBaseURL()
	}
	cookies := scraper.ParseCookieString(opts.Cookie)
	detailURL := fmt.Sprintf("%s/moviepages/%s/index.html", baseURL, val)

	resp, err := client.Get(ctx, detailURL, nil, cookies)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == 404 {
		return nil, scraper.ErrNotFound
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("caribbeancom HTTP %d", resp.StatusCode)
	}

	utf8Body := scraper.DecodeEUCJP(resp.Body)
	text := string(utf8Body)
	if m := reCaribPageNumber.FindStringSubmatch(text); len(m) == 2 && !strings.EqualFold(m[1], val) {
		return nil, scraper.ErrNotFound
	}

	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(utf8Body))
	if err != nil {
		return nil, fmt.Errorf("parse caribbeancom: %w", err)
	}

	info := doc.Find("div.movie-info").First()
	title := scraper.CleanText(info.Find(`h1[itemprop="name"]`).First().Text())
	if title == "" {
		return nil, scraper.ErrNotFound
	}

	rm := &scraper.RawMetadata{
		Site:       s.Name(),
		Number:     val,
		Title:      title,
		Studio:     "カリビアンコム",
		Plot:       scraper.CleanText(info.Find(`p[itemprop="description"]`).First().Text()),
		PosterURLs: []string{fmt.Sprintf("%s/moviepages/%s/images/jacket.jpg", baseURL, val)},
		ThumbURLs:  []string{fmt.Sprintf("%s/moviepages/%s/images/l_l.jpg", baseURL, val)},
		SourceURL:  detailURL,
	}

	info.Find(`a[itemprop="actor"] span[itemprop="name"]`).Each(func(_ int, sel *goquery.Selection) {
		if name := scraper.CleanText(sel.Text()); name != "" {
			rm.Actors = append(rm.Actors, scraper.RawActor{Name: name})
		}
	})
	info.Find("a.spec-item").Each(func(_ int, sel *goquery.Selection) {
		if tag := scraper.CleanText(sel.Text()); tag != "" {
			rm.Tags = append(rm.Tags, tag)
		}
	})
	info.Find("li").Each(func(_ int, li *goquery.Selection) {
		st := scraper.CleanText(li.Find("span.spec-title").First().Text())
		switch st {
		case "配信日":
			rm.ReleaseDate = strings.ReplaceAll(scraper.CleanText(li.Find("span.spec-content").First().Text()), "/", "-")
		case "シリーズ":
			rm.Series = scraper.CleanText(li.Find("a").First().Text())
		}
	})

	if dur, ok := info.Find(`span[itemprop="duration"]`).Attr("content"); ok {
		if dm := reCaribDuration.FindStringSubmatch(dur); len(dm) == 3 {
			h, _ := strconv.Atoi(dm[1])
			mi, _ := strconv.Atoi(dm[2])
			rm.Runtime = h*60 + mi
		}
	}

	for _, reSample := range reCaribSamples {
		if sm := reSample.FindStringSubmatch(text); len(sm) == 2 && sm[1] != "" {
			rm.TrailerURLs = []string{strings.ReplaceAll(sm[1], `\/`, `/`)}
			break
		}
	}

	doc.Find("div.movie-gallery a.gallery-item").Each(func(_ int, a *goquery.Selection) {
		href, _ := a.Attr("href")
		href = strings.TrimSpace(href)
		if href != "" && !strings.HasPrefix(href, "/member/") {
			rm.Extrafanart = append(rm.Extrafanart, scraper.ResolveURL(baseURL, href))
		}
	})

	return rm, nil
}
