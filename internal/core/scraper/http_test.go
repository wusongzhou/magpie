package scraper

import (
	"context"
	"net/http"
	"testing"
)

type recordingHTTPClient struct {
	lastHeaders map[string]string
	resp        *HTTPResponse
}

func (c *recordingHTTPClient) Get(_ context.Context, _ string, headers map[string]string, _ map[string]string) (*HTTPResponse, error) {
	c.lastHeaders = headers
	return c.resp, nil
}

func (c *recordingHTTPClient) PostForm(_ context.Context, _ string, _ map[string]string, headers map[string]string, _ map[string]string) (*HTTPResponse, error) {
	c.lastHeaders = headers
	return c.resp, nil
}

func (c *recordingHTTPClient) PostJSON(_ context.Context, _ string, _ any, headers map[string]string, _ map[string]string) (*HTTPResponse, error) {
	c.lastHeaders = headers
	return c.resp, nil
}

func TestWrapWithUserAgent(t *testing.T) {
	base := &recordingHTTPClient{resp: &HTTPResponse{StatusCode: http.StatusOK}}
	if got := WrapWithUserAgent(base, "   "); got != base {
		t.Fatalf("expected original client when userAgent is blank")
	}
	if got := WrapWithUserAgent(nil, "CustomUA/1.0"); got != nil {
		t.Fatalf("expected nil when base client is nil")
	}

	wrapped := WrapWithUserAgent(base, "  CustomUA/1.0  ")
	callerHeaders := map[string]string{"Accept": "text/html"}

	if _, err := wrapped.Get(context.Background(), "https://example.com/", callerHeaders, nil); err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if base.lastHeaders["User-Agent"] != "CustomUA/1.0" {
		t.Fatalf("expected injected User-Agent on Get, got %q", base.lastHeaders["User-Agent"])
	}
	if _, mutated := callerHeaders["User-Agent"]; mutated {
		t.Fatalf("caller headers map should not be mutated")
	}

	if _, err := wrapped.PostForm(context.Background(), "https://example.com/", nil, nil, nil); err != nil {
		t.Fatalf("PostForm failed: %v", err)
	}
	if base.lastHeaders["User-Agent"] != "CustomUA/1.0" {
		t.Fatalf("expected injected User-Agent on PostForm, got %q", base.lastHeaders["User-Agent"])
	}

	if _, err := wrapped.PostJSON(context.Background(), "https://example.com/", nil, map[string]string{"user-agent": "Explicit/2.0"}, nil); err != nil {
		t.Fatalf("PostJSON failed: %v", err)
	}
	if base.lastHeaders["user-agent"] != "Explicit/2.0" {
		t.Fatalf("expected explicit User-Agent to be preserved, got %+v", base.lastHeaders)
	}
	if _, dup := base.lastHeaders["User-Agent"]; dup {
		t.Fatalf("did not expect duplicate User-Agent header: %+v", base.lastHeaders)
	}
}

func TestIsCloudflareChallenge(t *testing.T) {
	tests := []struct {
		name string
		resp *HTTPResponse
		want bool
	}{
		{
			name: "nil response",
			resp: nil,
			want: false,
		},
		{
			name: "200 ok",
			resp: &HTTPResponse{
				StatusCode: http.StatusOK,
				Headers:    http.Header{"Cf-Mitigated": {"challenge"}},
			},
			want: false,
		},
		{
			name: "403 cf-mitigated challenge",
			resp: &HTTPResponse{
				StatusCode: http.StatusForbidden,
				Headers:    http.Header{"Cf-Mitigated": {"challenge"}},
			},
			want: true,
		},
		{
			name: "403 cloudflare body marker",
			resp: &HTTPResponse{
				StatusCode: http.StatusForbidden,
				Headers:    http.Header{"Server": {"cloudflare"}},
				Body:       []byte("<html><head><title>Just a moment...</title></head></html>"),
			},
			want: true,
		},
		{
			name: "503 cloudflare challenge platform",
			resp: &HTTPResponse{
				StatusCode: http.StatusServiceUnavailable,
				Headers:    http.Header{"Server": {"cloudflare"}},
				Body:       []byte("<script src='/cdn-cgi/challenge-platform/h/g/orchestrate'></script>"),
			},
			want: true,
		},
		{
			name: "plain 403",
			resp: &HTTPResponse{
				StatusCode: http.StatusForbidden,
				Headers:    http.Header{"Server": {"nginx"}},
				Body:       []byte("Forbidden"),
			},
			want: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsCloudflareChallenge(tc.resp); got != tc.want {
				t.Fatalf("IsCloudflareChallenge(%s) = %v, want %v", tc.name, got, tc.want)
			}
		})
	}
}

func TestSecChUaForUserAgent(t *testing.T) {
	if got, want := secChUaForUserAgent(defaultUserAgent), `"Not:A-Brand";v="99", "Google Chrome";v="150", "Chromium";v="150"`; got != want {
		t.Fatalf("secChUaForUserAgent(defaultUserAgent) = %q, want %q", got, want)
	}
	if got, want := secChUaForUserAgent("Mozilla/5.0 Chrome/134.0.0.0 Safari/537.36"), `"Not:A-Brand";v="99", "Google Chrome";v="134", "Chromium";v="134"`; got != want {
		t.Fatalf("secChUaForUserAgent(Chrome/134) = %q, want %q", got, want)
	}
	if got := secChUaForUserAgent("Mozilla/5.0 Firefox/135.0"); got != "" {
		t.Fatalf("secChUaForUserAgent(Firefox) = %q, want empty", got)
	}
}
