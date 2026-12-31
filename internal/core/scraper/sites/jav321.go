package sites

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"

	"magpie/internal/core/parsing"
	"magpie/internal/core/scraper"
)

var reJav321Runtime = regexp.MustCompile(`(\d+)`)

type Jav321Site struct{}

func NewJav321Site() *Jav321Site {
	return &Jav321Site{}
}

func (s *Jav321Site) Name() string            { return scraper.SiteJav321 }
func (s *Jav321Site) DisplayName() string     { return "Jav321" }
func (s *Jav321Site) DefaultBaseURL() string  { return "https://www.jav321.com" }
func (s *Jav321Site) SameOriginReferer() bool { return false }

func cleanJav321URL(raw string) string {
	raw = strings.TrimSpace(raw)
	scheme, rest, ok := strings.Cut(raw, "://")
	if !ok {
		return raw
	}
	host, path, hasSlash := strings.Cut(rest, "/")
	if !hasSlash {
		return raw
	}
	return scheme + "://" + host + "/" + strings.TrimLeft(path, "/")
}

func jav321FieldText(doc *goquery.Document, label string) string {
	var found string
	doc.Find("b").EachWithBreak(func(_ int, sel *goquery.Selection) bool {
		if !strings.Contains(sel.Text(), label) {
			return true
		}
		node := sel.Get(0)
		if node == nil {
			return true
		}
		for sib := node.NextSibling; sib != nil; sib = sib.NextSibling {
			if sib.Type == html.ElementNode && sib.Data == "b" {
				break
			}
			if sib.Type == html.TextNode {
				txt := strings.TrimLeft(scraper.CleanText(sib.Data), ":： ")
				if txt != "" {
					found = txt
					return false
				}
			}
		}
		return true
	})
	return found
}

func jav321FieldLinks(doc *goquery.Document, label string) []string {
	var results []string
	doc.Find("b").EachWithBreak(func(_ int, sel *goquery.Selection) bool {
		if !strings.Contains(sel.Text(), label) {
			return true
		}
		node := sel.Get(0)
		if node == nil {
			return true
		}
		for sib := node.NextSibling; sib != nil; sib = sib.NextSibling {
			if sib.Type == html.ElementNode && sib.Data == "b" {
				break
			}
			if sib.Type == html.ElementNode && sib.Data == "a" {
				var txt strings.Builder
				for c := sib.FirstChild; c != nil; c = c.NextSibling {
					if c.Type == html.TextNode {
						txt.WriteString(c.Data)
					}
				}
				if cleaned := scraper.CleanText(txt.String()); cleaned != "" {
					results = append(results, cleaned)
				}
			}
		}
		return false
	})
	return results
}

func (s *Jav321Site) Fetch(ctx context.Context, client scraper.HTTPClient, number string, opts scraper.FetchOptions) (*scraper.RawMetadata, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = s.DefaultBaseURL()
	}

	searchURL := baseURL + "/search"
	headers := map[string]string{
		"Referer": baseURL + "/",
	}
	cookies := scraper.ParseCookieString(opts.Cookie)

	resp, err := client.PostForm(ctx, searchURL, map[string]string{"sn": strings.TrimSpace(number)}, headers, cookies)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == 403 {
		return nil, scraper.ErrBlocked
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("jav321 search HTTP %d", resp.StatusCode)
	}

	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(resp.Body))
	if err != nil {
		return nil, fmt.Errorf("parse jav321 html: %w", err)
	}

	foundNum := jav321FieldText(doc, "品番")
	if foundNum == "" || parsing.SelectNumberIndex([]string{foundNum}, number) < 0 {
		return nil, scraper.ErrNotFound
	}

	title := scraper.CleanText(doc.Find("div.panel-heading h3").First().Text())
	if title == "" {
		return nil, scraper.ErrNotFound
	}

	studios := jav321FieldLinks(doc, "メーカー")
	studio := ""
	if len(studios) > 0 {
		studio = studios[0]
	}

	seriesList := jav321FieldLinks(doc, "シリーズ")
	series := ""
	if len(seriesList) > 0 {
		series = seriesList[0]
	}

	actorNames := jav321FieldLinks(doc, "出演者")
	actors := make([]scraper.RawActor, 0, len(actorNames))
	for _, n := range actorNames {
		actors = append(actors, scraper.RawActor{Name: n, Gender: "unknown"})
	}

	tags := jav321FieldLinks(doc, "ジャンル")
	releaseDate := jav321FieldText(doc, "配信開始日")

	var runtime int
	if m := reJav321Runtime.FindStringSubmatch(jav321FieldText(doc, "収録時間")); len(m) == 2 {
		runtime, _ = strconv.Atoi(m[1])
	}

	panelImg, _ := doc.Find("div.panel-body img").First().Attr("src")
	panelImg = cleanJav321URL(scraper.ResolveURL(baseURL, panelImg))

	var samples []string
	doc.Find(`a[href^="/snapshot/"] img`).Each(func(_ int, sel *goquery.Selection) {
		if src, ok := sel.Attr("src"); ok && strings.TrimSpace(src) != "" {
			samples = append(samples, cleanJav321URL(scraper.ResolveURL(baseURL, src)))
		}
	})

	var thumbURLs []string
	var extrafanart []string
	if len(samples) > 0 {
		thumbURLs = []string{samples[0]}
		if len(samples) > 1 {
			extrafanart = samples[1:]
		}
	} else if panelImg != "" {
		thumbURLs = []string{panelImg}
	}

	var posterURLs []string
	if panelImg != "" {
		posterURLs = []string{panelImg}
	}

	plot := ""
	doc.Find("div.panel-body div.row div.col-md-12").EachWithBreak(func(_ int, sel *goquery.Selection) bool {
		if txt := scraper.CleanText(sel.Text()); txt != "" {
			plot = txt
			return false
		}
		return true
	})

	pageURL := resp.FinalURL
	if href, ok := doc.Find(`ul.dropdown-menu a[href*="/video/"]`).First().Attr("href"); ok && href != "" {
		pageURL = scraper.ResolveURL(baseURL, href)
	}

	return &scraper.RawMetadata{
		Site:        s.Name(),
		Number:      foundNum,
		Title:       title,
		ReleaseDate: releaseDate,
		Runtime:     runtime,
		Plot:        plot,
		Studio:      studio,
		Series:      series,
		Actors:      actors,
		Tags:        tags,
		PosterURLs:  posterURLs,
		ThumbURLs:   thumbURLs,
		Extrafanart: extrafanart,
		SourceURL:   pageURL,
	}, nil
}
