package sites

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"magpie/internal/core/scraper"
)

var d2passSampleOrder = []string{"720p.mp4", "1080p.mp4", "480p.mp4", "360p.mp4", "240p.mp4"}

type D2PassSite struct {
	name        string
	displayName string
	defaultURL  string
	studio      string
	pattern     *regexp.Regexp
	jacketPath  string // e.g. "/dyn/dla/images/movies/%s/jacket/jacket.jpg"
	galleryPath string // e.g. "/assets/sample/%s/popu/%s"
}

func NewOnePondoSite() *D2PassSite {
	return &D2PassSite{
		name:        scraper.SiteOnePondo,
		displayName: "一本道 (1Pondo)",
		defaultURL:  "https://www.1pondo.tv",
		studio:      "一本道",
		pattern:     regexp.MustCompile(`^\d{6}_\d{3}$`),
		jacketPath:  "/dyn/dla/images/movies/%s/jacket/jacket.jpg",
		galleryPath: "/assets/sample/%s/popu/%s",
	}
}

func NewTenMusumeSite() *D2PassSite {
	return &D2PassSite{
		name:        scraper.SiteTenMusume,
		displayName: "天然むすめ (10Musume)",
		defaultURL:  "https://www.10musume.com",
		studio:      "天然むすめ",
		pattern:     regexp.MustCompile(`^\d{6}_\d{2}$`),
		jacketPath:  "/moviepages/%s/images/jacket.jpg",
		galleryPath: "/assets/sample/%s/%s",
	}
}

func NewPacoPacoMamaSite() *D2PassSite {
	return &D2PassSite{
		name:        scraper.SitePacoPacoMama,
		displayName: "パコパコママ",
		defaultURL:  "https://www.pacopacomama.com",
		studio:      "パコパコママ",
		pattern:     regexp.MustCompile(`^\d{6}_\d{3}$`),
		galleryPath: "/assets/sample/%s/l/%s",
	}
}

func NewMuramuraSite() *D2PassSite {
	return &D2PassSite{
		name:        scraper.SiteMuramura,
		displayName: "ムラムラ (Muramura)",
		defaultURL:  "https://www.muramura.tv",
		studio:      "ムラムラ",
		pattern:     regexp.MustCompile(`^\d{6}_\d{3,4}$`),
	}
}

func (s *D2PassSite) Name() string            { return s.name }
func (s *D2PassSite) DisplayName() string     { return s.displayName }
func (s *D2PassSite) DefaultBaseURL() string  { return s.defaultURL }
func (s *D2PassSite) SameOriginReferer() bool { return false }

func (s *D2PassSite) ProbeSpec(baseURL string, _ string) (string, map[string]string, string) {
	return baseURL + "/dyn/phpauto/category.json", nil, ""
}

func (s *D2PassSite) Fetch(ctx context.Context, client scraper.HTTPClient, number string, opts scraper.FetchOptions) (*scraper.RawMetadata, error) {
	val := strings.TrimSpace(number)
	if !s.pattern.MatchString(val) {
		return nil, scraper.ErrNotFound
	}
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = s.defaultURL
	}
	cookies := scraper.ParseCookieString(opts.Cookie)
	detailAPI := fmt.Sprintf("%s/dyn/phpauto/movie_details/movie_id/%s.json", baseURL, val)

	resp, err := client.Get(ctx, detailAPI, nil, cookies)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == 404 {
		return nil, scraper.ErrNotFound
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("%s detail HTTP %d", s.name, resp.StatusCode)
	}

	var movie struct {
		MovieID     string   `json:"MovieID"`
		Title       string   `json:"Title"`
		TitleEn     string   `json:"TitleEn"`
		Desc        string   `json:"Desc"`
		DescEn      string   `json:"DescEn"`
		Release     string   `json:"Release"`
		Duration    int      `json:"Duration"`
		Series      string   `json:"Series"`
		ActressesJa []string `json:"ActressesJa"`
		ActressesEn []string `json:"ActressesEn"`
		UCNAME      []string `json:"UCNAME"`
		Gallery     bool     `json:"Gallery"`
		HasGallery  bool     `json:"HasGallery"`
		MovieThumb  string   `json:"MovieThumb"`
		ThumbHigh   string   `json:"ThumbHigh"`
		SampleFiles []struct {
			FileName string `json:"FileName"`
			URL      string `json:"URL"`
		} `json:"SampleFiles"`
	}
	if err := json.Unmarshal(resp.Body, &movie); err != nil {
		return nil, fmt.Errorf("parse %s json: %w", s.name, err)
	}
	if movie.MovieID == "" || !strings.EqualFold(movie.MovieID, val) {
		return nil, scraper.ErrNotFound
	}

	title := scraper.CleanText(movie.Title)
	if title == "" {
		title = scraper.CleanText(movie.TitleEn)
	}
	plot := strings.TrimSpace(movie.Desc)
	if plot == "" {
		plot = strings.TrimSpace(movie.DescEn)
	}

	rm := &scraper.RawMetadata{
		Site:        s.name,
		Number:      movie.MovieID,
		Title:       title,
		ReleaseDate: strings.TrimSpace(movie.Release),
		Plot:        plot,
		Studio:      s.studio,
		Series:      scraper.CleanText(movie.Series),
		Tags:        movie.UCNAME,
		SourceURL:   fmt.Sprintf("%s/moviepages/%s/index.html", baseURL, movie.MovieID),
	}
	if movie.Duration > 0 {
		rm.Runtime = movie.Duration / 60
	}

	actors := movie.ActressesJa
	if len(actors) == 0 {
		actors = movie.ActressesEn
	}
	for _, a := range actors {
		if name := scraper.CleanText(a); name != "" {
			rm.Actors = append(rm.Actors, scraper.RawActor{Name: name})
		}
	}

	if s.jacketPath != "" {
		rm.PosterURLs = append(rm.PosterURLs, baseURL+fmt.Sprintf(s.jacketPath, movie.MovieID))
	}
	if strings.TrimSpace(movie.MovieThumb) != "" {
		rm.PosterURLs = append(rm.PosterURLs, strings.TrimSpace(movie.MovieThumb))
	}
	if strings.TrimSpace(movie.ThumbHigh) != "" {
		rm.ThumbURLs = []string{strings.TrimSpace(movie.ThumbHigh)}
	}

	byName := map[string]string{}
	firstSample := ""
	for _, sf := range movie.SampleFiles {
		if sf.URL != "" {
			byName[sf.FileName] = sf.URL
			if firstSample == "" {
				firstSample = sf.URL
			}
		}
	}
	for _, pref := range d2passSampleOrder {
		if u, ok := byName[pref]; ok {
			rm.TrailerURLs = []string{u}
			break
		}
	}
	if len(rm.TrailerURLs) == 0 && firstSample != "" {
		rm.TrailerURLs = []string{firstSample}
	}

	if movie.Gallery {
		gURL := fmt.Sprintf("%s/dyn/dla/json/movie_gallery/%s.json", baseURL, movie.MovieID)
		if gResp, gErr := client.Get(ctx, gURL, nil, cookies); gErr == nil && gResp.StatusCode == 200 {
			var g struct {
				MovieID string `json:"MovieID"`
				Rows    []struct {
					Img       string `json:"Img"`
					Protected bool   `json:"Protected"`
				} `json:"Rows"`
			}
			if json.Unmarshal(gResp.Body, &g) == nil && (g.MovieID == "" || strings.EqualFold(g.MovieID, movie.MovieID)) {
				for _, row := range g.Rows {
					if row.Img != "" && !row.Protected {
						rm.Extrafanart = append(rm.Extrafanart, baseURL+"/dyn/dla/images/"+row.Img)
					}
				}
			}
		}
	} else if movie.HasGallery && s.galleryPath != "" {
		gURL := fmt.Sprintf("%s/dyn/phpauto/movie_galleries/movie_id/%s.json", baseURL, movie.MovieID)
		if gResp, gErr := client.Get(ctx, gURL, nil, cookies); gErr == nil && gResp.StatusCode == 200 {
			var g struct {
				MovieID string `json:"MovieID"`
				Rows    []struct {
					Filename  string `json:"Filename"`
					Protected bool   `json:"Protected"`
				} `json:"Rows"`
			}
			if json.Unmarshal(gResp.Body, &g) == nil && (g.MovieID == "" || strings.EqualFold(g.MovieID, movie.MovieID)) {
				for _, row := range g.Rows {
					if row.Filename != "" && !row.Protected {
						rm.Extrafanart = append(rm.Extrafanart, baseURL+fmt.Sprintf(s.galleryPath, movie.MovieID, row.Filename))
					}
				}
			}
		}
	}

	return rm, nil
}
