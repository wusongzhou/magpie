package scraper

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	fhttp "github.com/bogdanfinn/fhttp"
	tls_client "github.com/bogdanfinn/tls-client"
	"github.com/bogdanfinn/tls-client/profiles"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/transform"
)

const defaultUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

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
	for k, v := range headers {
		if strings.TrimSpace(v) != "" {
			req.Header.Set(k, v)
		}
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
		"Accept":          "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8",
		"Accept-Language": "zh-CN,zh;q=0.9,en;q=0.8",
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
