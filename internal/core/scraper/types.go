package scraper

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
)

const (
	SiteJavDB        = "javdb"
	SiteJavBus       = "javbus"
	SiteJav321       = "jav321"
	SiteDMM          = "dmm"
	SiteMGStage      = "mgstage"
	SiteJavLibrary   = "javlibrary"
	SiteAVSOX        = "avsox"
	SiteOnePondo     = "1pondo"
	SiteTenMusume    = "10musume"
	SitePacoPacoMama = "pacopacomama"
	SiteMuramura     = "muramura"
	SiteCaribbeanCom = "caribbeancom"
	SiteHeyzo        = "heyzo"
	SiteH4610        = "h4610"
	SiteC0930        = "c0930"
	SiteH0930        = "h0930"
	SiteFC2          = "fc2"
	SiteFC2PPVDB     = "fc2ppvdb"
	SiteAirav        = "airav"
	SiteIqqtv        = "iqqtv"
	SiteFreeJavBT    = "freejavbt"
	SiteThePornDB    = "theporndb"
	SiteGetchu       = "getchu"
	SiteKin8         = "kin8"
	SiteFC2Club      = "fc2club"
	SiteXCity        = "xcity"
)

var (
	ErrNotFound      = errors.New("number not found on site")
	ErrLoginRequired = errors.New("site requires login cookie")
	ErrBlocked       = errors.New("request blocked by site")
)

type RawActor struct {
	Name     string `json:"name"`
	Gender   string `json:"gender,omitempty"`
	ImageURL string `json:"imageUrl,omitempty"`
}

type RawMetadata struct {
	Site          string     `json:"site"`
	Number        string     `json:"number"`
	Title         string     `json:"title,omitempty"`
	OriginalTitle string     `json:"originalTitle,omitempty"`
	ReleaseDate   string     `json:"releaseDate,omitempty"`
	Runtime       int        `json:"runtime,omitempty"`
	Plot          string     `json:"plot,omitempty"`
	Studio        string     `json:"studio,omitempty"`
	Publisher     string     `json:"publisher,omitempty"`
	Series        string     `json:"series,omitempty"`
	Director      string     `json:"director,omitempty"`
	Actors        []RawActor `json:"actors,omitempty"`
	Tags          []string   `json:"tags,omitempty"`
	PosterURLs    []string   `json:"posterUrls,omitempty"`
	ThumbURLs     []string   `json:"thumbUrls,omitempty"`
	Extrafanart   []string   `json:"extrafanart,omitempty"`
	TrailerURLs   []string   `json:"trailerUrls,omitempty"`
	Score         *float64   `json:"score,omitempty"`
	ScoreMax      float64    `json:"scoreMax,omitempty"`
	SourceURL     string     `json:"sourceUrl,omitempty"`
}

type FetchOptions struct {
	ProxyURL       string
	TimeoutSeconds int
	BaseURL        string
	Cookie         string
	APIToken       string
	ContentType    string
}

type HTTPResponse struct {
	StatusCode int
	Body       []byte
	FinalURL   string
	Headers    http.Header
}

// HTTPClient abstracts HTTP GET/POST so scrapers and resource downloaders are fully testable offline.
type HTTPClient interface {
	Get(ctx context.Context, rawURL string, headers map[string]string, cookies map[string]string) (*HTTPResponse, error)
	PostForm(ctx context.Context, rawURL string, data map[string]string, headers map[string]string, cookies map[string]string) (*HTTPResponse, error)
	PostJSON(ctx context.Context, rawURL string, payload any, headers map[string]string, cookies map[string]string) (*HTTPResponse, error)
}

// Site defines a metadata scraping source.
type Site interface {
	Name() string
	DisplayName() string
	DefaultBaseURL() string
	SameOriginReferer() bool
	Fetch(ctx context.Context, client HTTPClient, number string, opts FetchOptions) (*RawMetadata, error)
}

// ProbeableSite is an optional interface implemented by sites whose connectivity probe
// differs from a plain GET to baseURL + "/".
type ProbeableSite interface {
	ProbeSpec(baseURL string, token string) (probeURL string, headers map[string]string, skipReason string)
}

func RawMetadataToMap(r *RawMetadata) map[string]any {
	if r == nil {
		return nil
	}
	b, err := json.Marshal(r)
	if err != nil {
		return nil
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		return nil
	}
	return out
}

func RawMetadataFromMap(site string, m map[string]any) (*RawMetadata, error) {
	if m == nil {
		return nil, nil
	}
	b, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	var out RawMetadata
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	if out.Site == "" {
		out.Site = site
	}
	return &out, nil
}
