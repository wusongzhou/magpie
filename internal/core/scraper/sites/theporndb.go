package sites

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"magpie/internal/core/parsing"
	"magpie/internal/core/scraper"
)

var (
	reTPDBWestern = regexp.MustCompile(`(?i)^([A-Za-z][A-Za-z0-9]{1,24})\.(\d{2}|\d{4})\.(\d{2})\.(\d{2})$`)
	reTPDBNonAlnm = regexp.MustCompile(`[^a-z0-9]+`)
)

type ThePornDBSite struct{}

func NewThePornDBSite() *ThePornDBSite { return &ThePornDBSite{} }

func (s *ThePornDBSite) Name() string            { return scraper.SiteThePornDB }
func (s *ThePornDBSite) DisplayName() string     { return "ThePornDB" }
func (s *ThePornDBSite) DefaultBaseURL() string  { return "https://api.theporndb.net" }
func (s *ThePornDBSite) SameOriginReferer() bool { return false }

func (s *ThePornDBSite) ProbeSpec(baseURL string, token string) (string, map[string]string, string) {
	if strings.TrimSpace(token) == "" {
		return "", nil, "未配置 API Token"
	}
	return baseURL + "/auth/user", map[string]string{
		"Authorization": "Bearer " + strings.TrimSpace(token),
		"Accept":        "application/json",
	}, ""
}

type tpdbMedia struct {
	Full   string `json:"full"`
	Large  string `json:"large"`
	Medium string `json:"medium"`
	Small  string `json:"small"`
}

func (m *tpdbMedia) best() string {
	if m == nil {
		return ""
	}
	for _, u := range []string{m.Full, m.Large, m.Medium, m.Small} {
		if strings.TrimSpace(u) != "" {
			return strings.TrimSpace(u)
		}
	}
	return ""
}

type tpdbRecord struct {
	ID          string     `json:"id"`
	Slug        string     `json:"slug"`
	Type        string     `json:"type"`
	ExternalID  string     `json:"external_id"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Date        string     `json:"date"`
	Duration    int        `json:"duration"`
	Rating      float64    `json:"rating"`
	Poster      string     `json:"poster"`
	Image       string     `json:"image"`
	Posters     *tpdbMedia `json:"posters"`
	Background  *tpdbMedia `json:"background"`
	Site        *struct {
		Name string `json:"name"`
	} `json:"site"`
	Performers []struct {
		Name  string `json:"name"`
		Extra *struct {
			Gender string `json:"gender"`
		} `json:"extra"`
	} `json:"performers"`
	Directors []struct {
		Name string `json:"name"`
	} `json:"directors"`
	Tags []struct {
		Name string `json:"name"`
	} `json:"tags"`
}

func tpdbFoldStudio(s string) string {
	return reTPDBNonAlnm.ReplaceAllString(strings.ToLower(strings.TrimSpace(s)), "")
}

func tpdbEndpoints(contentType string) []string {
	switch strings.ToLower(strings.TrimSpace(contentType)) {
	case "censored", "amateur", "hentai":
		return []string{"jav"}
	case "western":
		return []string{"movies", "scenes"}
	default:
		return []string{"scenes"}
	}
}

func tpdbPickRecord(records []tpdbRecord, number string) *tpdbRecord {
	// 1. Exact external_id match.
	var extMatches []tpdbRecord
	for _, r := range records {
		if r.ExternalID != "" && parsing.SelectNumberIndex([]string{r.ExternalID}, number) >= 0 {
			extMatches = append(extMatches, r)
		}
	}
	if len(extMatches) == 1 {
		return &extMatches[0]
	}

	// 2. Western studio + date match (e.g. Blacked.26.03.29 -> 2026-03-29).
	if m := reTPDBWestern.FindStringSubmatch(strings.TrimSpace(number)); len(m) == 5 {
		studio := tpdbFoldStudio(m[1])
		year := m[2]
		if len(year) == 2 {
			year = "20" + year
		}
		targetDate := fmt.Sprintf("%s-%s-%s", year, m[3], m[4])
		var cands []tpdbRecord
		for _, r := range records {
			rStudio := ""
			if r.Site != nil {
				rStudio = tpdbFoldStudio(r.Site.Name)
			}
			if r.Date == targetDate && rStudio == studio {
				cands = append(cands, r)
			}
		}
		if len(cands) == 1 {
			return &cands[0]
		}
	}
	return nil
}

func (s *ThePornDBSite) Fetch(ctx context.Context, client scraper.HTTPClient, number string, opts scraper.FetchOptions) (*scraper.RawMetadata, error) {
	token := strings.TrimSpace(opts.APIToken)
	if token == "" {
		return nil, scraper.ErrLoginRequired
	}
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = s.DefaultBaseURL()
	}
	headers := map[string]string{
		"Authorization": "Bearer " + token,
		"Accept":        "application/json",
	}

	endpoints := tpdbEndpoints(opts.ContentType)
	for _, field := range []string{"parse", "external_id"} {
		var records []tpdbRecord
		for _, ep := range endpoints {
			q := url.Values{}
			q.Set(field, number)
			q.Set("per_page", "25")
			reqURL := fmt.Sprintf("%s/%s?%s", baseURL, ep, q.Encode())
			resp, err := client.Get(ctx, reqURL, headers, nil)
			if err != nil {
				return nil, err
			}
			if resp.StatusCode == 401 || resp.StatusCode == 403 {
				return nil, scraper.ErrLoginRequired
			}
			if resp.StatusCode >= 400 {
				continue
			}
			var env struct {
				Data []tpdbRecord `json:"data"`
			}
			if json.Unmarshal(resp.Body, &env) == nil {
				records = append(records, env.Data...)
			}
		}
		if hit := tpdbPickRecord(records, number); hit != nil {
			return s.toRawMetadata(hit, number), nil
		}
	}
	return nil, scraper.ErrNotFound
}

func (s *ThePornDBSite) toRawMetadata(r *tpdbRecord, number string) *scraper.RawMetadata {
	rm := &scraper.RawMetadata{
		Site:        s.Name(),
		Number:      number,
		Title:       scraper.CleanText(r.Title),
		ReleaseDate: strings.TrimSpace(r.Date),
		Plot:        strings.TrimSpace(r.Description),
		ScoreMax:    5.0,
	}
	if r.Duration > 0 {
		rm.Runtime = r.Duration / 60
	}
	if r.Rating > 0 {
		v := r.Rating
		rm.Score = &v
	}
	if r.Site != nil {
		rm.Studio = scraper.CleanText(r.Site.Name)
	}
	if len(r.Directors) > 0 {
		rm.Director = scraper.CleanText(r.Directors[0].Name)
	}
	for _, p := range r.Performers {
		if name := scraper.CleanText(p.Name); name != "" {
			gender := ""
			if p.Extra != nil {
				switch strings.ToLower(p.Extra.Gender) {
				case "female", "male":
					gender = strings.ToLower(p.Extra.Gender)
				}
			}
			rm.Actors = append(rm.Actors, scraper.RawActor{Name: name, Gender: gender})
		}
	}
	for _, t := range r.Tags {
		if name := scraper.CleanText(t.Name); name != "" {
			rm.Tags = append(rm.Tags, name)
		}
	}
	if poster := r.Posters.best(); poster != "" {
		rm.PosterURLs = []string{poster}
	} else if strings.TrimSpace(r.Poster) != "" {
		rm.PosterURLs = []string{strings.TrimSpace(r.Poster)}
	} else if strings.TrimSpace(r.Image) != "" {
		rm.PosterURLs = []string{strings.TrimSpace(r.Image)}
	}
	if r.Background != nil && strings.TrimSpace(r.Background.Small) != "" {
		rm.ThumbURLs = []string{strings.TrimSpace(r.Background.Small)}
	}
	key := r.Slug
	if key == "" {
		key = r.ID
	}
	if key != "" {
		seg := "scenes"
		switch strings.ToLower(r.Type) {
		case "movie":
			seg = "movies"
		case "jav":
			seg = "jav"
		}
		rm.SourceURL = fmt.Sprintf("https://theporndb.net/%s/%s", seg, key)
	}
	return rm
}
