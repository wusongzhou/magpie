package sites

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"magpie/internal/core/scraper"
)

var (
	reH4610Number   = regexp.MustCompile(`^(?i)(H4610|C0930|H0930)-([A-Za-z0-9]+)$`)
	reH4610OwnID    = regexp.MustCompile(`movie_id\s*:\s*'([A-Za-z0-9]+)'`)
	reH4610Duration = regexp.MustCompile(`PT(?:(\d+)H)?(?:(\d+)M)?`)
	reH4610JSONLD   = regexp.MustCompile(`(?s)<script type="application/ld\+json">(.*?)</script>`)
)

type H4610Site struct {
	name        string
	displayName string
	defaultURL  string
	prefix      string
	studio      string
}

func NewH4610Site() *H4610Site {
	return &H4610Site{
		name:        scraper.SiteH4610,
		displayName: "エッチな4610",
		defaultURL:  "https://www.h4610.com",
		prefix:      "H4610",
		studio:      "エッチな4610",
	}
}

func NewC0930Site() *H4610Site {
	return &H4610Site{
		name:        scraper.SiteC0930,
		displayName: "エッチな0930 (人妻)",
		defaultURL:  "https://www.c0930.com",
		prefix:      "C0930",
		studio:      "エッチな0930",
	}
}

func NewH0930Site() *H4610Site {
	return &H4610Site{
		name:        scraper.SiteH0930,
		displayName: "エッチな0930 (熟女)",
		defaultURL:  "https://www.h0930.com",
		prefix:      "H0930",
		studio:      "エッチな0930",
	}
}

func (s *H4610Site) Name() string            { return s.name }
func (s *H4610Site) DisplayName() string     { return s.displayName }
func (s *H4610Site) DefaultBaseURL() string  { return s.defaultURL }
func (s *H4610Site) SameOriginReferer() bool { return false }

func (s *H4610Site) Fetch(ctx context.Context, client scraper.HTTPClient, number string, opts scraper.FetchOptions) (*scraper.RawMetadata, error) {
	m := reH4610Number.FindStringSubmatch(strings.TrimSpace(number))
	if len(m) != 3 || !strings.EqualFold(m[1], s.prefix) {
		return nil, scraper.ErrNotFound
	}
	movieID := m[2]
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = s.defaultURL
	}
	cookies := scraper.ParseCookieString(opts.Cookie)
	detailURL := fmt.Sprintf("%s/moviepages/%s/index.html", baseURL, movieID)

	resp, err := client.Get(ctx, detailURL, nil, cookies)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == 404 {
		return nil, scraper.ErrNotFound
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("%s HTTP %d", s.name, resp.StatusCode)
	}

	utf8Body := scraper.DecodeEUCJP(resp.Body)
	text := string(utf8Body)
	own := reH4610OwnID.FindStringSubmatch(text)
	if len(own) != 2 || !strings.EqualFold(own[1], movieID) {
		return nil, scraper.ErrNotFound
	}

	ldMatch := reH4610JSONLD.FindStringSubmatch(text)
	if len(ldMatch) != 2 {
		return nil, scraper.ErrNotFound
	}
	var ld map[string]any
	if err := json.Unmarshal([]byte(ldMatch[1]), &ld); err != nil {
		return nil, scraper.ErrNotFound
	}

	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(utf8Body))
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", s.name, err)
	}
	title := scraper.CleanText(doc.Find("div.moviePlay_title h1").First().Text())
	if title == "" {
		return nil, scraper.ErrNotFound
	}

	rm := &scraper.RawMetadata{
		Site:      s.name,
		Number:    s.prefix + "-" + movieID,
		Title:     title,
		Studio:    s.studio,
		SourceURL: detailURL,
	}

	if desc, ok := ld["description"].(string); ok {
		rm.Plot = strings.TrimSpace(desc)
	}
	if dateCreated, ok := ld["dateCreated"].(string); ok {
		dc := strings.TrimSpace(dateCreated)
		if len(dc) >= 10 {
			dc = dc[:10]
		}
		rm.ReleaseDate = dc
	}
	if dur, ok := ld["duration"].(string); ok {
		if dm := reH4610Duration.FindStringSubmatch(dur); len(dm) == 3 {
			h, _ := strconv.Atoi(dm[1])
			mi, _ := strconv.Atoi(dm[2])
			rm.Runtime = h*60 + mi
		}
	}

	switch actorVal := ld["actor"].(type) {
	case map[string]any:
		if name, ok := actorVal["name"].(string); ok && scraper.CleanText(name) != "" {
			rm.Actors = append(rm.Actors, scraper.RawActor{Name: scraper.CleanText(name)})
		}
	case []any:
		for _, item := range actorVal {
			if am, ok := item.(map[string]any); ok {
				if name, ok := am["name"].(string); ok && scraper.CleanText(name) != "" {
					rm.Actors = append(rm.Actors, scraper.RawActor{Name: scraper.CleanText(name)})
				}
			} else if name, ok := item.(string); ok && scraper.CleanText(name) != "" {
				rm.Actors = append(rm.Actors, scraper.RawActor{Name: scraper.CleanText(name)})
			}
		}
	case string:
		if name := scraper.CleanText(actorVal); name != "" {
			rm.Actors = append(rm.Actors, scraper.RawActor{Name: name})
		}
	}

	if img, ok := ld["image"].(string); ok && strings.TrimSpace(img) != "" {
		img = strings.TrimSpace(img)
		if strings.HasPrefix(img, "//") {
			img = "https:" + img
		}
		rm.ThumbURLs = []string{img}
	}
	if vid, ok := ld["video"].(map[string]any); ok {
		if cu, ok := vid["contentUrl"].(string); ok && strings.TrimSpace(cu) != "" {
			rm.TrailerURLs = []string{strings.TrimSpace(cu)}
		}
	}

	doc.Find("dt").Each(func(_ int, dt *goquery.Selection) {
		if scraper.CleanText(dt.Text()) == "プレイ内容" {
			raw := strings.ReplaceAll(dt.NextFiltered("dd").First().Text(), "\u3000", " ")
			for _, part := range strings.Fields(raw) {
				if part != "" {
					rm.Tags = append(rm.Tags, part)
				}
			}
		}
	})

	return rm, nil
}
