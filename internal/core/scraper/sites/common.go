package sites

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"magpie/internal/core/scraper"
)

func resolveBaseURL(opts scraper.FetchOptions, defaultURL string) string {
	base := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if base != "" {
		return base
	}
	return strings.TrimRight(defaultURL, "/")
}

func fetchDocument(
	ctx context.Context,
	client scraper.HTTPClient,
	rawURL string,
	headers map[string]string,
	cookies map[string]string,
) (*goquery.Document, *scraper.HTTPResponse, error) {
	resp, err := client.Get(ctx, rawURL, headers, cookies)
	if err != nil {
		return nil, nil, err
	}
	if resp.StatusCode == 403 {
		return nil, resp, scraper.ErrBlocked
	}
	if resp.StatusCode == 404 {
		return nil, resp, scraper.ErrNotFound
	}
	if resp.StatusCode >= 400 {
		return nil, resp, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(resp.Body))
	if err != nil {
		return nil, resp, err
	}
	return doc, resp, nil
}
