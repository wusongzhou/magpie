package sites

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"

	"magpie/internal/core/scraper"
)

const (
	dmmPicsCDN    = "https://pics.dmm.co.jp"
	dmmHighResCDN = "https://awsimgsrc.dmm.co.jp/pics_dig"
)

var (
	reDMMNumber         = regexp.MustCompile(`(?i)([a-z]+)-?(\d+)`)
	reDMMDetailEscaped  = regexp.MustCompile(`detailUrl\\":\\"(.*?)\\"`)
	reDMMDetailPlain    = regexp.MustCompile(`"detailUrl":"(.*?)"`)
	reDMMCID            = regexp.MustCompile(`(?:cid|id|content)=([^/&?]+)`)
	reDMMStorePrefix    = regexp.MustCompile(`^(?:d\d+|\d+)`)
	reDMMCIDPrefix      = regexp.MustCompile(`^[a-z]_\d+`)
	reDMMCIDSuffix      = regexp.MustCompile(`(so|sp|tk|hd|hhb|hib)$`)
	reDMMCIDParts       = regexp.MustCompile(`^(\d*[a-z]+)(0*)(\d+)`)
	reDMMSampleNum      = regexp.MustCompile(`-(\d+)\.jpg$`)
	reDMMDate           = regexp.MustCompile(`(\d{4}[-/]\d{1,2}[-/]\d{1,2})`)
	reDMMInt            = regexp.MustCompile(`(\d+)`)
	reDMMFanzaTrailerID = regexp.MustCompile(`/([^/]+)/playlist\.m3u8`)
)

const dmmDigitalGraphQL = `query FetchDigitalContent($id: ID!) {
  ppvContent(id: $id) {
    title
    description
    deliveryStartDate
    duration
    actresses { name }
    directors { name }
    series { name }
    maker { name }
    label { name }
    genres { name }
    packageImage { largeUrl mediumUrl }
    sampleImages { imageUrl largeImageUrl }
    sample2DMovie { highestMovieUrl }
  }
  reviewSummary(contentId: $id) {
    average
  }
}`

const dmmFanzaTVGraphQL = `query FetchFanzaTvPlusContent($id: ID!, $device: Device!, $isForeign: Boolean) {
  fanzaTvPlus(device: $device) {
    content(id: $id, isForeign: $isForeign) {
      title
      description(format: HTML)
      packageImage
      packageLargeImage
      startDeliveryAt
      sampleMovie { url }
      samplePictures { imageLarge }
      actresses { name }
      directors { name }
      series { name }
      maker { name }
      label { name }
      genres { name }
      reviewSummary { averagePoint }
      playInfo { duration }
    }
  }
}`

type DMMSite struct{}

func NewDMMSite() *DMMSite { return &DMMSite{} }

func (s *DMMSite) Name() string            { return scraper.SiteDMM }
func (s *DMMSite) DisplayName() string     { return "DMM / FANZA" }
func (s *DMMSite) DefaultBaseURL() string  { return "https://www.dmm.co.jp" }
func (s *DMMSite) SameOriginReferer() bool { return false }

func dmmCategory(u string) string {
	switch {
	case strings.Contains(u, "tv.dmm.co.jp"):
		return "fanza_tv"
	case strings.Contains(u, "/digital/") || strings.Contains(u, "video.dmm.co.jp"):
		return "digital"
	case strings.Contains(u, "/mono/"):
		return "mono"
	case strings.Contains(u, "/prime/"):
		return "prime"
	case strings.Contains(u, "/monthly/"):
		return "monthly"
	case strings.Contains(u, "/rental/"):
		return "rental"
	default:
		return "other"
	}
}

func dmmCategoryPriority(cat string) int {
	switch cat {
	case "digital":
		return 100
	case "fanza_tv":
		return 90
	case "mono":
		return 60
	case "prime":
		return 50
	case "monthly":
		return 40
	case "rental":
		return 30
	default:
		return 0
	}
}

func dmmHighResURL(picsURL string) string {
	if !strings.HasPrefix(picsURL, dmmPicsCDN+"/") {
		return ""
	}
	rel := strings.TrimPrefix(picsURL, dmmPicsCDN+"/")
	if strings.HasPrefix(rel, "mono/movie/") {
		segs := strings.Split(strings.TrimPrefix(rel, "mono/movie/"), "/")
		if len(segs) > 2 {
			rel = "mono/movie/" + strings.Join(segs[len(segs)-2:], "/")
		}
		return dmmHighResCDN + "/" + rel
	}
	if strings.HasPrefix(rel, "digital/video/") || strings.HasPrefix(rel, "digital/amateur/") {
		return dmmHighResCDN + "/" + rel
	}
	return ""
}

func dmmImageCandidates(raw string) []string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return nil
	}
	if strings.HasPrefix(u, dmmPicsCDN+"/") || strings.HasPrefix(u, dmmHighResCDN+"/") {
		u = strings.Split(strings.Split(u, "?")[0], "#")[0]
	}
	if strings.HasPrefix(u, dmmHighResCDN+"/") {
		return []string{u}
	}
	if hi := dmmHighResURL(u); hi != "" {
		return []string{hi, u}
	}
	return []string{u}
}

func dmmPosterCandidates(coverURL string) []string {
	u := strings.TrimSpace(coverURL)
	if strings.HasPrefix(u, dmmPicsCDN+"/") || strings.HasPrefix(u, dmmHighResCDN+"/") {
		u = strings.Split(strings.Split(u, "?")[0], "#")[0]
	}
	if !strings.HasSuffix(u, "pl.jpg") {
		return nil
	}
	return dmmImageCandidates(strings.TrimSuffix(u, "pl.jpg") + "ps.jpg")
}

func dmmHighResSample(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return ""
	}
	u = strings.Split(strings.Split(u, "?")[0], "#")[0]
	loc := reDMMSampleNum.FindStringSubmatchIndex(u)
	if loc == nil {
		return ""
	}
	stem := strings.TrimSuffix(u[:loc[0]], "jp")
	num := u[loc[2]:loc[3]]
	return fmt.Sprintf("%sjp-%s.jpg", stem, num)
}

func dmmCIDToNumber(cid string, retail bool) string {
	cleaned := strings.ToLower(strings.TrimSpace(cid))
	if retail {
		stripped := reDMMStorePrefix.ReplaceAllString(cleaned, "")
		if len(stripped) > 0 && stripped[0] >= 'a' && stripped[0] <= 'z' {
			cleaned = stripped
		}
	}
	cleaned = reDMMCIDPrefix.ReplaceAllString(cleaned, "")
	cleaned = reDMMCIDSuffix.ReplaceAllString(cleaned, "")
	m := reDMMCIDParts.FindStringSubmatch(cleaned)
	if len(m) != 4 {
		return strings.ToUpper(cid)
	}
	prefix, zeros, digits := m[1], m[2], m[3]
	if retail {
		return strings.ToUpper(prefix) + "-" + zeros + digits
	}
	return strings.ToUpper(prefix) + "-" + digits
}

func dmmReleaseDate(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		jst := time.FixedZone("JST", 9*3600)
		return t.In(jst).Format("2006-01-02")
	}
	if m := reDMMDate.FindStringSubmatch(s); len(m) == 2 {
		parts := strings.Split(strings.ReplaceAll(m[1], "/", "-"), "-")
		if len(parts) == 3 {
			y, _ := strconv.Atoi(parts[0])
			mo, _ := strconv.Atoi(parts[1])
			d, _ := strconv.Atoi(parts[2])
			return fmt.Sprintf("%04d-%02d-%02d", y, mo, d)
		}
	}
	return ""
}

func (s *DMMSite) Fetch(ctx context.Context, client scraper.HTTPClient, number string, opts scraper.FetchOptions) (*scraper.RawMetadata, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = s.DefaultBaseURL()
	}
	cookies := scraper.ParseCookieString(opts.Cookie)
	if _, ok := cookies["age_check_done"]; !ok {
		cookies["age_check_done"] = "1"
	}

	m := reDMMNumber.FindStringSubmatch(strings.ToLower(strings.TrimSpace(number)))
	if len(m) != 3 {
		return nil, scraper.ErrNotFound
	}
	prefix, digits := m[1], m[2]
	if len(digits) >= 5 && strings.HasPrefix(digits, "00") {
		digits = digits[2:]
	}
	padded := fmt.Sprintf("%s%05s", prefix, digits)
	short := prefix + digits

	searchURLs := []string{
		fmt.Sprintf("%s/search/=/searchstr=%s/sort=ranking/", baseURL, padded),
		fmt.Sprintf("%s/search/=/searchstr=%s/sort=ranking/", baseURL, short),
	}

	foundSet := map[string]struct{}{}
	rePadded := regexp.MustCompile(`[^a-z]` + regexp.QuoteMeta(padded) + `(?:[^0-9]|$)`)
	reShort := regexp.MustCompile(`[^a-z]` + regexp.QuoteMeta(short) + `(?:[^0-9]|$)`)

	for _, su := range searchURLs {
		resp, err := client.Get(ctx, su, nil, cookies)
		if err != nil || resp.StatusCode >= 400 {
			continue
		}
		text := string(resp.Body)
		matches := reDMMDetailEscaped.FindAllStringSubmatch(text, -1)
		if len(matches) == 0 {
			matches = reDMMDetailPlain.FindAllStringSubmatch(text, -1)
		}
		for _, mm := range matches {
			u := strings.ReplaceAll(mm[1], `\/`, `/`)
			u = strings.ReplaceAll(u, `\u002F`, `/`)
			if rePadded.MatchString(u) || reShort.MatchString(u) {
				foundSet[u] = struct{}{}
			}
		}
		if len(foundSet) > 0 {
			break
		}
	}

	if len(foundSet) == 0 {
		return nil, scraper.ErrNotFound
	}

	candidates := make([]string, 0, len(foundSet))
	for u := range foundSet {
		candidates = append(candidates, u)
	}
	sort.Slice(candidates, func(i, j int) bool {
		pi := dmmCategoryPriority(dmmCategory(candidates[i]))
		pj := dmmCategoryPriority(dmmCategory(candidates[j]))
		if pi != pj {
			return pi > pj
		}
		cidI := ""
		if cm := reDMMCID.FindStringSubmatch(candidates[i]); len(cm) == 2 {
			cidI = strings.ToLower(cm[1])
		}
		cidJ := ""
		if cm := reDMMCID.FindStringSubmatch(candidates[j]); len(cm) == 2 {
			cidJ = strings.ToLower(cm[1])
		}
		ei := cidI == padded || cidI == short
		ej := cidJ == padded || cidJ == short
		if ei != ej {
			return ei
		}
		return candidates[i] > candidates[j]
	})

	detailURL := candidates[0]
	cat := dmmCategory(detailURL)
	switch cat {
	case "digital":
		return s.scrapeDigital(ctx, client, detailURL)
	case "fanza_tv":
		return s.scrapeFanzaTV(ctx, client, detailURL)
	case "mono", "prime", "monthly", "rental":
		return s.scrapeHTML(ctx, client, detailURL, cat, cookies)
	default:
		return nil, scraper.ErrNotFound
	}
}

func (s *DMMSite) scrapeDigital(ctx context.Context, client scraper.HTTPClient, detailURL string) (*scraper.RawMetadata, error) {
	cm := reDMMCID.FindStringSubmatch(detailURL)
	if len(cm) != 2 {
		return nil, scraper.ErrNotFound
	}
	cid := cm[1]
	payload := map[string]any{
		"operationName": "FetchDigitalContent",
		"variables":     map[string]any{"id": cid},
		"query":         dmmDigitalGraphQL,
	}
	resp, err := client.PostJSON(ctx, "https://api.video.dmm.co.jp/graphql", payload, nil, nil)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("dmm digital graphql HTTP %d", resp.StatusCode)
	}

	var parsed struct {
		Data struct {
			PPVContent *struct {
				Title             string `json:"title"`
				Description       string `json:"description"`
				DeliveryStartDate string `json:"deliveryStartDate"`
				Duration          int    `json:"duration"`
				Actresses         []struct {
					Name string `json:"name"`
				} `json:"actresses"`
				Directors []struct {
					Name string `json:"name"`
				} `json:"directors"`
				Series *struct {
					Name string `json:"name"`
				} `json:"series"`
				Maker *struct {
					Name string `json:"name"`
				} `json:"maker"`
				Label *struct {
					Name string `json:"name"`
				} `json:"label"`
				Genres []struct {
					Name string `json:"name"`
				} `json:"genres"`
				PackageImage *struct {
					LargeURL  string `json:"largeUrl"`
					MediumURL string `json:"mediumUrl"`
				} `json:"packageImage"`
				SampleImages []struct {
					ImageURL      string `json:"imageUrl"`
					LargeImageURL string `json:"largeImageUrl"`
				} `json:"sampleImages"`
				Sample2DMovie *struct {
					HighestMovieURL string `json:"highestMovieUrl"`
				} `json:"sample2DMovie"`
			} `json:"ppvContent"`
			ReviewSummary *struct {
				Average *float64 `json:"average"`
			} `json:"reviewSummary"`
		} `json:"data"`
	}
	if err := json.Unmarshal(resp.Body, &parsed); err != nil {
		return nil, fmt.Errorf("parse dmm digital json: %w", err)
	}
	c := parsed.Data.PPVContent
	if c == nil || strings.TrimSpace(c.Title) == "" {
		return nil, scraper.ErrNotFound
	}

	rm := &scraper.RawMetadata{
		Site:        s.Name(),
		Number:      dmmCIDToNumber(cid, false),
		Title:       scraper.CleanText(c.Title),
		Plot:        strings.TrimSpace(c.Description),
		ReleaseDate: dmmReleaseDate(c.DeliveryStartDate),
		ScoreMax:    5.0,
		SourceURL:   detailURL,
	}
	if c.Duration > 0 {
		rm.Runtime = c.Duration / 60
	}
	if c.Maker != nil {
		rm.Studio = scraper.CleanText(c.Maker.Name)
	}
	if c.Label != nil {
		rm.Publisher = scraper.CleanText(c.Label.Name)
	}
	if c.Series != nil {
		rm.Series = scraper.CleanText(c.Series.Name)
	}
	if len(c.Directors) > 0 {
		rm.Director = scraper.CleanText(c.Directors[0].Name)
	}
	for _, a := range c.Actresses {
		if name := scraper.CleanText(a.Name); name != "" {
			rm.Actors = append(rm.Actors, scraper.RawActor{Name: name})
		}
	}
	for _, g := range c.Genres {
		if name := scraper.CleanText(g.Name); name != "" {
			rm.Tags = append(rm.Tags, name)
		}
	}
	if c.PackageImage != nil {
		thumb := strings.TrimSpace(c.PackageImage.LargeURL)
		if thumb == "" {
			thumb = strings.TrimSpace(c.PackageImage.MediumURL)
		}
		if thumb != "" {
			rm.ThumbURLs = []string{thumb}
		}
		if med := strings.TrimSpace(c.PackageImage.MediumURL); med != "" {
			rm.PosterURLs = []string{med}
		}
	}
	for _, img := range c.SampleImages {
		raw := img.LargeImageURL
		if raw == "" {
			raw = img.ImageURL
		}
		if hi := dmmHighResSample(raw); hi != "" {
			rm.Extrafanart = append(rm.Extrafanart, hi)
		}
	}
	if c.Sample2DMovie != nil && strings.TrimSpace(c.Sample2DMovie.HighestMovieURL) != "" {
		rm.TrailerURLs = []string{strings.TrimSpace(c.Sample2DMovie.HighestMovieURL)}
	}
	if parsed.Data.ReviewSummary != nil && parsed.Data.ReviewSummary.Average != nil {
		v := *parsed.Data.ReviewSummary.Average
		rm.Score = &v
	}
	return rm, nil
}

func (s *DMMSite) scrapeFanzaTV(ctx context.Context, client scraper.HTTPClient, detailURL string) (*scraper.RawMetadata, error) {
	cm := reDMMCID.FindStringSubmatch(detailURL)
	if len(cm) != 2 {
		return nil, scraper.ErrNotFound
	}
	cid := cm[1]
	payload := map[string]any{
		"operationName": "FetchFanzaTvPlusContent",
		"variables": map[string]any{
			"id":        cid,
			"device":    "BROWSER",
			"isForeign": false,
		},
		"query": dmmFanzaTVGraphQL,
	}
	resp, err := client.PostJSON(ctx, "https://api.tv.dmm.co.jp/graphql", payload, nil, nil)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("dmm fanza tv graphql HTTP %d", resp.StatusCode)
	}

	var parsed struct {
		Data struct {
			FanzaTvPlus *struct {
				Content *struct {
					Title             string `json:"title"`
					Description       string `json:"description"`
					PackageImage      string `json:"packageImage"`
					PackageLargeImage string `json:"packageLargeImage"`
					StartDeliveryAt   string `json:"startDeliveryAt"`
					SampleMovie       *struct {
						URL string `json:"url"`
					} `json:"sampleMovie"`
					SamplePictures []struct {
						ImageLarge string `json:"imageLarge"`
					} `json:"samplePictures"`
					Actresses []struct {
						Name string `json:"name"`
					} `json:"actresses"`
					Directors []struct {
						Name string `json:"name"`
					} `json:"directors"`
					Series *struct {
						Name string `json:"name"`
					} `json:"series"`
					Maker *struct {
						Name string `json:"name"`
					} `json:"maker"`
					Label *struct {
						Name string `json:"name"`
					} `json:"label"`
					Genres []struct {
						Name string `json:"name"`
					} `json:"genres"`
					ReviewSummary *struct {
						AveragePoint *float64 `json:"averagePoint"`
					} `json:"reviewSummary"`
					PlayInfo *struct {
						Duration int `json:"duration"`
					} `json:"playInfo"`
				} `json:"content"`
			} `json:"fanzaTvPlus"`
		} `json:"data"`
	}
	if err := json.Unmarshal(resp.Body, &parsed); err != nil {
		return nil, fmt.Errorf("parse fanza tv json: %w", err)
	}
	if parsed.Data.FanzaTvPlus == nil || parsed.Data.FanzaTvPlus.Content == nil || strings.TrimSpace(parsed.Data.FanzaTvPlus.Content.Title) == "" {
		return nil, scraper.ErrNotFound
	}
	c := parsed.Data.FanzaTvPlus.Content
	rm := &scraper.RawMetadata{
		Site:        s.Name(),
		Number:      dmmCIDToNumber(cid, false),
		Title:       scraper.CleanText(c.Title),
		Plot:        strings.TrimSpace(c.Description),
		ReleaseDate: dmmReleaseDate(c.StartDeliveryAt),
		ScoreMax:    5.0,
		SourceURL:   detailURL,
	}
	if c.PlayInfo != nil && c.PlayInfo.Duration > 0 {
		rm.Runtime = c.PlayInfo.Duration / 60
	}
	if c.Maker != nil {
		rm.Studio = scraper.CleanText(c.Maker.Name)
	}
	if c.Label != nil {
		rm.Publisher = scraper.CleanText(c.Label.Name)
	}
	if c.Series != nil {
		rm.Series = scraper.CleanText(c.Series.Name)
	}
	if len(c.Directors) > 0 {
		rm.Director = scraper.CleanText(c.Directors[0].Name)
	}
	for _, a := range c.Actresses {
		if name := scraper.CleanText(a.Name); name != "" {
			rm.Actors = append(rm.Actors, scraper.RawActor{Name: name})
		}
	}
	for _, g := range c.Genres {
		if name := scraper.CleanText(g.Name); name != "" {
			rm.Tags = append(rm.Tags, name)
		}
	}
	if c.PackageImage != "" {
		rm.PosterURLs = []string{c.PackageImage}
	}
	if c.PackageLargeImage != "" {
		rm.ThumbURLs = []string{c.PackageLargeImage}
	}
	for _, sp := range c.SamplePictures {
		if sp.ImageLarge != "" {
			rm.Extrafanart = append(rm.Extrafanart, sp.ImageLarge)
		}
	}
	if c.SampleMovie != nil && c.SampleMovie.URL != "" {
		mp4 := strings.ReplaceAll(c.SampleMovie.URL, "hlsvideo", "litevideo")
		if tm := reDMMFanzaTrailerID.FindStringSubmatch(mp4); len(tm) == 2 {
			rm.TrailerURLs = []string{strings.ReplaceAll(mp4, "playlist.m3u8", tm[1]+"_sm_w.mp4")}
		}
	}
	if c.ReviewSummary != nil && c.ReviewSummary.AveragePoint != nil {
		v := *c.ReviewSummary.AveragePoint
		rm.Score = &v
	}
	return rm, nil
}

func (s *DMMSite) scrapeHTML(ctx context.Context, client scraper.HTTPClient, detailURL, cat string, cookies map[string]string) (*scraper.RawMetadata, error) {
	resp, err := client.Get(ctx, detailURL, nil, cookies)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == 404 {
		return nil, scraper.ErrNotFound
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("dmm detail HTTP %d", resp.StatusCode)
	}

	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(resp.Body))
	if err != nil {
		return nil, fmt.Errorf("parse dmm detail: %w", err)
	}

	cid := ""
	if cm := reDMMCID.FindStringSubmatch(detailURL); len(cm) == 2 {
		cid = cm[1]
	}
	retail := cat == "mono" || cat == "rental"
	rm := &scraper.RawMetadata{
		Site:      s.Name(),
		Number:    dmmCIDToNumber(cid, retail),
		ScoreMax:  5.0,
		SourceURL: detailURL,
	}

	rm.Title = scraper.CleanText(doc.Find("h1#title, h1.item.fn.bold, h1").First().Text())

	var ld map[string]any
	if ldText := strings.TrimSpace(doc.Find(`script[type="application/ld+json"]`).First().Text()); ldText != "" {
		_ = json.Unmarshal([]byte(ldText), &ld)
	}
	if rm.Title == "" && ld != nil {
		if name, ok := ld["name"].(string); ok {
			rm.Title = scraper.CleanText(name)
		}
	}
	if rm.Title == "" {
		return nil, scraper.ErrNotFound
	}

	// Table-based metadata rows (mono / rental)
	doc.Find("table tr").Each(func(_ int, tr *goquery.Selection) {
		cells := tr.Children()
		if cells.Length() < 2 {
			return
		}
		label := scraper.CleanText(cells.Eq(0).Text())
		val := cells.Eq(1)
		switch {
		case (strings.Contains(label, "発売日") || strings.Contains(label, "配信開始日")) && cat != "rental":
			if rm.ReleaseDate == "" {
				rm.ReleaseDate = dmmReleaseDate(val.Text())
			}
		case strings.Contains(label, "収録時間"):
			if rm.Runtime == 0 {
				if m := reDMMInt.FindStringSubmatch(val.Text()); len(m) == 2 {
					rm.Runtime, _ = strconv.Atoi(m[1])
				}
			}
		case strings.Contains(label, "メーカー"):
			if rm.Studio == "" {
				rm.Studio = scraper.CleanText(val.Find("a").First().Text())
			}
		case strings.Contains(label, "レーベル"):
			if rm.Publisher == "" {
				rm.Publisher = scraper.CleanText(val.Find("a").First().Text())
			}
		case strings.Contains(label, "シリーズ"):
			if rm.Series == "" {
				rm.Series = scraper.CleanText(val.Find("a").First().Text())
			}
		case strings.Contains(label, "監督"):
			if rm.Director == "" {
				rm.Director = scraper.CleanText(val.Find("a").First().Text())
			}
		case strings.Contains(label, "出演者"):
			if len(rm.Actors) == 0 {
				val.Find("a").Each(func(_ int, a *goquery.Selection) {
					if name := scraper.CleanText(a.Text()); name != "" {
						rm.Actors = append(rm.Actors, scraper.RawActor{Name: name})
					}
				})
			}
		case strings.Contains(label, "ジャンル"):
			if len(rm.Tags) == 0 {
				val.Find("a").Each(func(_ int, a *goquery.Selection) {
					if tag := scraper.CleanText(a.Text()); tag != "" {
						rm.Tags = append(rm.Tags, tag)
					}
				})
			}
		}
	})

	if len(rm.Actors) == 0 {
		doc.Find("span#performer a, td#fn-visibleActor div a").Each(func(_ int, a *goquery.Selection) {
			if name := scraper.CleanText(a.Text()); name != "" {
				rm.Actors = append(rm.Actors, scraper.RawActor{Name: name})
			}
		})
	}

	cover := ""
	if ld != nil {
		switch img := ld["image"].(type) {
		case string:
			cover = img
		case []any:
			if len(img) > 0 {
				if first, ok := img[0].(string); ok {
					cover = first
				}
			}
		}
	}
	if cover == "" {
		cover, _ = doc.Find(`meta[property="og:image"]`).Attr("content")
	}
	cover = strings.ReplaceAll(strings.TrimSpace(cover), "ps.jpg", "pl.jpg")
	if cover != "" {
		rm.ThumbURLs = dmmImageCandidates(cover)
		rm.PosterURLs = dmmPosterCandidates(cover)
	}

	seenSample := map[string]struct{}{}
	addSample := func(raw string) {
		hi := dmmHighResSample(raw)
		if hi == "" {
			return
		}
		if _, dup := seenSample[hi]; !dup {
			seenSample[hi] = struct{}{}
			rm.Extrafanart = append(rm.Extrafanart, hi)
		}
	}
	doc.Find("#sample-image-block a").Each(func(_ int, a *goquery.Selection) {
		if href, ok := a.Attr("href"); ok {
			addSample(href)
		}
		if img := a.Find("img").First(); img.Length() > 0 {
			if lazy, ok := img.Attr("data-lazy"); ok {
				addSample(lazy)
			}
			if src, ok := img.Attr("src"); ok {
				addSample(src)
			}
		}
	})

	if plot := scraper.CleanText(doc.Find("p.mg-b20, .clear p").First().Text()); plot != "" {
		rm.Plot = plot
	}

	scoreStr := strings.ReplaceAll(scraper.CleanText(doc.Find("p.d-review__average strong").First().Text()), "点", "")
	if v, err := strconv.ParseFloat(scoreStr, 64); err == nil && v > 0 {
		rm.Score = &v
	} else if ld != nil {
		if ar, ok := ld["aggregateRating"].(map[string]any); ok {
			switch rv := ar["ratingValue"].(type) {
			case float64:
				if rv > 0 {
					rm.Score = &rv
				}
			case string:
				if v, err := strconv.ParseFloat(rv, 64); err == nil && v > 0 {
					rm.Score = &v
				}
			}
		}
	}

	return rm, nil
}
