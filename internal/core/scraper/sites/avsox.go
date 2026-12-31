package sites

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"magpie/internal/core/parsing"
	"magpie/internal/core/scraper"
)

type AVSOXSite struct{}

func NewAVSOXSite() *AVSOXSite { return &AVSOXSite{} }

func (s *AVSOXSite) Name() string            { return scraper.SiteAVSOX }
func (s *AVSOXSite) DisplayName() string     { return "AVSOX" }
func (s *AVSOXSite) DefaultBaseURL() string  { return "https://avsox.shop" }
func (s *AVSOXSite) SameOriginReferer() bool { return false }

func avsoxFirstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if c := scraper.CleanText(v); c != "" {
			return c
		}
	}
	return ""
}

func avsoxNamed(raw json.RawMessage, prefix string) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		var arr []map[string]any
		if arrErr := json.Unmarshal(raw, &arr); arrErr == nil && len(arr) > 0 {
			obj = arr[0]
		}
	}
	if obj == nil {
		return ""
	}
	for _, suffix := range []string{"", "_cn", "_ja", "_en", "_tw"} {
		if v, ok := obj[prefix+"Name"+suffix].(string); ok {
			if c := scraper.CleanText(v); c != "" {
				return c
			}
		}
	}
	return ""
}

func avsoxNamedList(raw json.RawMessage, prefix string) []string {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var arr []json.RawMessage
	if err := json.Unmarshal(raw, &arr); err != nil {
		return nil
	}
	var out []string
	for _, item := range arr {
		if name := avsoxNamed(item, prefix); name != "" {
			out = append(out, name)
		}
	}
	return out
}

func (s *AVSOXSite) callAPI(ctx context.Context, client scraper.HTTPClient, baseURL, method string, payload any, referer string, cookies map[string]string) (json.RawMessage, error) {
	shellResp, err := client.Get(ctx, baseURL+"/cn/", nil, cookies)
	if err != nil {
		return nil, err
	}
	token := ""
	if doc, pErr := goquery.NewDocumentFromReader(bytes.NewReader(shellResp.Body)); pErr == nil {
		token, _ = doc.Find(`meta[name="csrf-token"]`).Attr("content")
		token = strings.TrimSpace(token)
	}
	headers := map[string]string{
		"Accept":           "application/json, text/plain, */*",
		"Origin":           baseURL,
		"Referer":          referer,
		"X-Requested-With": "XMLHttpRequest",
	}
	if token != "" {
		headers["X-CSRF-Token"] = token
	}
	resp, err := client.PostJSON(ctx, baseURL+"/javu/data/api/"+method, payload, headers, cookies)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("avsox api %s HTTP %d", method, resp.StatusCode)
	}
	var env struct {
		Code int             `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(resp.Body, &env); err != nil {
		return nil, fmt.Errorf("parse avsox %s response: %w", method, err)
	}
	if env.Code != 200 || len(env.Data) == 0 || string(env.Data) == "null" {
		return nil, scraper.ErrNotFound
	}
	return env.Data, nil
}

func (s *AVSOXSite) Fetch(ctx context.Context, client scraper.HTTPClient, number string, opts scraper.FetchOptions) (*scraper.RawMetadata, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = s.DefaultBaseURL()
	}
	cookies := scraper.ParseCookieString(opts.Cookie)
	lang := "cn"

	referer := fmt.Sprintf("%s/%s/search/%s", baseURL, lang, url.PathEscape(number))
	searchData, err := s.callAPI(ctx, client, baseURL, "search", []any{
		map[string]any{"search": number, "lang": lang},
		60,
		1,
	}, referer, cookies)
	if err != nil {
		return nil, err
	}

	var items []struct {
		MovieID     string `json:"movieId"`
		MovieFanHao string `json:"movieFanHao"`
	}
	if err := json.Unmarshal(searchData, &items); err != nil || len(items) == 0 {
		return nil, scraper.ErrNotFound
	}

	cands := make([]string, 0, len(items))
	for _, it := range items {
		cands = append(cands, it.MovieFanHao)
	}
	idx := parsing.SelectNumberIndex(cands, number)
	if idx < 0 || strings.TrimSpace(items[idx].MovieID) == "" {
		return nil, scraper.ErrNotFound
	}
	movieID := items[idx].MovieID
	detailURL := fmt.Sprintf("%s/%s/movies/%s", baseURL, lang, movieID)

	movieData, err := s.callAPI(ctx, client, baseURL, "getMovie", []any{movieID, lang}, detailURL, cookies)
	if err != nil {
		return nil, err
	}

	var m struct {
		MovieID       string          `json:"movieId"`
		MovieFanHao   string          `json:"movieFanHao"`
		Title         string          `json:"title"`
		TitleJA       string          `json:"title_ja"`
		TitleEN       string          `json:"title_en"`
		TitleCN       string          `json:"title_cn"`
		TitleTW       string          `json:"title_tw"`
		ReleaseDate   string          `json:"releaseDate"`
		Length        int             `json:"length"`
		Description   string          `json:"description"`
		DescriptionCN string          `json:"description_cn"`
		DescriptionJA string          `json:"description_ja"`
		DescriptionEN string          `json:"description_en"`
		DescriptionTW string          `json:"description_tw"`
		PosterSmall   string          `json:"posterSmall"`
		PosterLarge   string          `json:"posterLarge"`
		SampleLarge   []string        `json:"sampleLarge"`
		Studio        json.RawMessage `json:"studio"`
		Star          json.RawMessage `json:"star"`
		Genre         json.RawMessage `json:"genre"`
		Director      json.RawMessage `json:"director"`
		Label         json.RawMessage `json:"label"`
		Series        json.RawMessage `json:"series"`
	}
	if err := json.Unmarshal(movieData, &m); err != nil {
		return nil, fmt.Errorf("parse avsox movie: %w", err)
	}
	if strings.TrimSpace(m.MovieFanHao) == "" {
		return nil, scraper.ErrNotFound
	}

	rm := &scraper.RawMetadata{
		Site:        s.Name(),
		Number:      m.MovieFanHao,
		Title:       avsoxFirstNonEmpty(m.Title, m.TitleCN, m.TitleJA, m.TitleEN, m.TitleTW),
		ReleaseDate: strings.TrimSpace(m.ReleaseDate),
		Runtime:     m.Length,
		Plot:        avsoxFirstNonEmpty(m.Description, m.DescriptionCN, m.DescriptionJA, m.DescriptionEN, m.DescriptionTW),
		Studio:      avsoxNamed(m.Studio, "studio"),
		Publisher:   avsoxNamed(m.Label, "label"),
		Series:      avsoxNamed(m.Series, "series"),
		Director:    avsoxNamed(m.Director, "director"),
		Tags:        avsoxNamedList(m.Genre, "genre"),
		SourceURL:   detailURL,
	}
	for _, star := range avsoxNamedList(m.Star, "star") {
		rm.Actors = append(rm.Actors, scraper.RawActor{Name: star})
	}
	if strings.TrimSpace(m.PosterSmall) != "" {
		rm.PosterURLs = []string{strings.TrimSpace(m.PosterSmall)}
	}
	if strings.TrimSpace(m.PosterLarge) != "" {
		rm.ThumbURLs = []string{strings.TrimSpace(m.PosterLarge)}
	}
	for _, img := range m.SampleLarge {
		if u := strings.TrimSpace(img); u != "" {
			rm.Extrafanart = append(rm.Extrafanart, u)
		}
	}
	return rm, nil
}
