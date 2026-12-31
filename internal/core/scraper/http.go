package scraper

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	fhttp "github.com/bogdanfinn/fhttp"
	tls_client "github.com/bogdanfinn/tls-client"
	"github.com/bogdanfinn/tls-client/profiles"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/transform"
)

const defaultUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/150.0.0.0 Safari/537.36"

var reChromeMajor = regexp.MustCompile(`Chrome/(\d+)\.`)

func secChUaForUserAgent(ua string) string {
	m := reChromeMajor.FindStringSubmatch(ua)
	if len(m) != 2 {
		return ""
	}
	return fmt.Sprintf(`"Not:A-Brand";v="99", "Google Chrome";v="%s", "Chromium";v="%s"`, m[1], m[1])
}

type tlsHTTPClient struct {
	client tls_client.HttpClient
}

// NewTLSClient creates a browser-impersonating pure-Go HTTP client with optional proxy.
func NewTLSClient(proxyURL string, timeoutSeconds int) (HTTPClient, error) {
	if timeoutSeconds <= 0 {
		timeoutSeconds = 30
	}
	opts := []tls_client.HttpClientOption{
		tls_client.WithTimeoutSeconds(timeoutSeconds),
		tls_client.WithClientProfile(profiles.DefaultClientProfile),
		tls_client.WithRandomTLSExtensionOrder(),
	}
	if trimmedProxy := strings.TrimSpace(proxyURL); trimmedProxy != "" {
		opts = append(opts, tls_client.WithProxyUrl(trimmedProxy))
	}

	c, err := tls_client.NewHttpClient(tls_client.NewNoopLogger(), opts...)
	if err != nil {
		return nil, fmt.Errorf("create tls http client: %w", err)
	}
	return &tlsHTTPClient{client: c}, nil
}

func (c *tlsHTTPClient) doRequest(
	ctx context.Context,
	method string,
	rawURL string,
	body io.Reader,
	defaultHeaders map[string]string,
	headers map[string]string,
	cookies map[string]string,
) (*HTTPResponse, error) {
	req, err := fhttp.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return nil, fmt.Errorf("build %s request: %w", method, err)
	}

	req.Header.Set("User-Agent", defaultUserAgent)
	for k, v := range defaultHeaders {
		req.Header.Set(k, v)
	}
	hasExplicitSecChUa := false
	for k, v := range headers {
		if strings.TrimSpace(v) != "" {
			req.Header.Set(k, v)
			if strings.EqualFold(k, "sec-ch-ua") {
				hasExplicitSecChUa = true
			}
		}
	}
	if _, isNav := defaultHeaders["Sec-Fetch-Mode"]; isNav && !hasExplicitSecChUa {
		if ch := secChUaForUserAgent(req.Header.Get("User-Agent")); ch != "" {
			req.Header.Set("Sec-Ch-Ua", ch)
		} else {
			req.Header.Del("Sec-Ch-Ua")
		}
	}
	req.Header[fhttp.HeaderOrderKey] = []string{
		"sec-ch-ua",
		"sec-ch-ua-mobile",
		"sec-ch-ua-platform",
		"upgrade-insecure-requests",
		"user-agent",
		"accept",
		"sec-fetch-site",
		"sec-fetch-mode",
		"sec-fetch-user",
		"sec-fetch-dest",
		"referer",
		"accept-encoding",
		"accept-language",
		"cookie",
	}

	if len(cookies) > 0 {
		parts := make([]string, 0, len(cookies))
		for k, v := range cookies {
			k = strings.TrimSpace(k)
			if k != "" {
				parts = append(parts, k+"="+v)
			}
		}
		if len(parts) > 0 {
			req.Header.Set("Cookie", strings.Join(parts, "; "))
		}
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http %s %s: %w", strings.ToLower(method), rawURL, err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read %s response %s: %w", strings.ToLower(method), rawURL, err)
	}

	stdHeaders := make(http.Header, len(resp.Header))
	for k, vals := range resp.Header {
		cp := make([]string, len(vals))
		copy(cp, vals)
		stdHeaders[k] = cp
	}

	finalURL := rawURL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}

	return &HTTPResponse{
		StatusCode: resp.StatusCode,
		Body:       respBody,
		FinalURL:   finalURL,
		Headers:    stdHeaders,
	}, nil
}

func (c *tlsHTTPClient) Get(ctx context.Context, rawURL string, headers map[string]string, cookies map[string]string) (*HTTPResponse, error) {
	return c.doRequest(ctx, fhttp.MethodGet, rawURL, nil, map[string]string{
		"Accept":                    "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8",
		"Accept-Language":           "zh-CN,zh;q=0.9,en;q=0.8",
		"Sec-Ch-Ua-Mobile":          "?0",
		"Sec-Ch-Ua-Platform":        `"Windows"`,
		"Sec-Fetch-Dest":            "document",
		"Sec-Fetch-Mode":            "navigate",
		"Sec-Fetch-Site":            "none",
		"Sec-Fetch-User":            "?1",
		"Upgrade-Insecure-Requests": "1",
	}, headers, cookies)
}

func (c *tlsHTTPClient) PostForm(ctx context.Context, rawURL string, data map[string]string, headers map[string]string, cookies map[string]string) (*HTTPResponse, error) {
	vals := url.Values{}
	for k, v := range data {
		vals.Set(k, v)
	}
	return c.doRequest(ctx, fhttp.MethodPost, rawURL, strings.NewReader(vals.Encode()), map[string]string{
		"Content-Type":    "application/x-www-form-urlencoded",
		"Accept":          "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
		"Accept-Language": "ja,zh-CN;q=0.9,en;q=0.8",
	}, headers, cookies)
}

func (c *tlsHTTPClient) PostJSON(ctx context.Context, rawURL string, payload any, headers map[string]string, cookies map[string]string) (*HTTPResponse, error) {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal json payload: %w", err)
	}
	return c.doRequest(ctx, fhttp.MethodPost, rawURL, bytes.NewReader(encoded), map[string]string{
		"Content-Type": "application/json",
		"Accept":       "application/json, text/plain, */*",
	}, headers, cookies)
}

// DecodeEUCJP decodes an EUC-JP byte slice into UTF-8, replacing malformed bytes gracefully.
func DecodeEUCJP(raw []byte) []byte {
	if len(raw) == 0 {
		return raw
	}
	out, _, err := transform.Bytes(japanese.EUCJP.NewDecoder(), raw)
	if err != nil {
		// Fall back to streaming reader which replaces invalid sequences.
		decoded, readErr := io.ReadAll(transform.NewReader(bytes.NewReader(raw), japanese.EUCJP.NewDecoder()))
		if readErr == nil && len(decoded) > 0 {
			return decoded
		}
		return raw
	}
	return out
}

// ParseCookieString parses a browser "k1=v1; k2=v2" cookie header into a map.
func ParseCookieString(raw string) map[string]string {
	out := map[string]string{}
	for _, part := range strings.Split(raw, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if k != "" {
			out[k] = v
		}
	}
	return out
}

// ResolveURL resolves href against baseRaw cleanly.
func ResolveURL(baseRaw, href string) string {
	href = strings.TrimSpace(href)
	if href == "" {
		return ""
	}
	base, err := url.Parse(baseRaw)
	if err != nil {
		return href
	}
	ref, err := url.Parse(href)
	if err != nil {
		return href
	}
	return base.ResolveReference(ref).String()
}

// CleanText strips newlines, carriage returns, NBSP, and surrounding whitespace.
func CleanText(s string) string {
	s = strings.ReplaceAll(s, "\u00a0", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(strings.Join(strings.Fields(s), " "))
}

type userAgentClient struct {
	base      HTTPClient
	userAgent string
}

// WrapWithUserAgent returns an HTTPClient that sets a default User-Agent header
// when the caller has not provided one explicitly.
func WrapWithUserAgent(base HTTPClient, userAgent string) HTTPClient {
	ua := strings.TrimSpace(userAgent)
	if base == nil || ua == "" {
		return base
	}
	return &userAgentClient{base: base, userAgent: ua}
}

func mergeUserAgent(headers map[string]string, ua string) map[string]string {
	merged := make(map[string]string, len(headers)+1)
	hasUA := false
	for k, v := range headers {
		merged[k] = v
		if strings.EqualFold(k, "user-agent") && strings.TrimSpace(v) != "" {
			hasUA = true
		}
	}
	if !hasUA {
		merged["User-Agent"] = ua
	}
	return merged
}

func (c *userAgentClient) Get(ctx context.Context, rawURL string, headers map[string]string, cookies map[string]string) (*HTTPResponse, error) {
	return c.base.Get(ctx, rawURL, mergeUserAgent(headers, c.userAgent), cookies)
}

func (c *userAgentClient) PostForm(ctx context.Context, rawURL string, data map[string]string, headers map[string]string, cookies map[string]string) (*HTTPResponse, error) {
	return c.base.PostForm(ctx, rawURL, data, mergeUserAgent(headers, c.userAgent), cookies)
}

func (c *userAgentClient) PostJSON(ctx context.Context, rawURL string, payload any, headers map[string]string, cookies map[string]string) (*HTTPResponse, error) {
	return c.base.PostJSON(ctx, rawURL, payload, mergeUserAgent(headers, c.userAgent), cookies)
}

// IsCloudflareChallenge reports whether an HTTP response is a Cloudflare JS/managed challenge page.
func IsCloudflareChallenge(resp *HTTPResponse) bool {
	if resp == nil || (resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusServiceUnavailable) {
		return false
	}
	if resp.Headers != nil {
		if strings.EqualFold(strings.TrimSpace(resp.Headers.Get("Cf-Mitigated")), "challenge") {
			return true
		}
		if strings.Contains(strings.ToLower(resp.Headers.Get("Server")), "cloudflare") {
			bodyLower := strings.ToLower(string(resp.Body))
			if strings.Contains(bodyLower, "just a moment...") ||
				strings.Contains(bodyLower, "cdn-cgi/challenge-platform") ||
				strings.Contains(bodyLower, "cf-browser-verification") {
				return true
			}
		}
	}
	return false
}
