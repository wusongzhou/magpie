package scraper

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestHostLimiterPacingAndCancellation(t *testing.T) {
	lim := NewHostLimiter(40 * time.Millisecond)

	// Same host should pace consecutive calls.
	start := time.Now()
	if err := lim.Wait(context.Background(), "https://example.com/1"); err != nil {
		t.Fatalf("first wait failed: %v", err)
	}
	if err := lim.Wait(context.Background(), "https://example.com/2"); err != nil {
		t.Fatalf("second wait failed: %v", err)
	}
	elapsed := time.Since(start)
	if elapsed < 30*time.Millisecond {
		t.Fatalf("expected same-host pacing >= 30ms, got %v", elapsed)
	}

	// Different hosts should NOT block each other.
	diffStart := time.Now()
	var wg sync.WaitGroup
	for _, u := range []string{"https://a.test/1", "https://b.test/1", "https://c.test/1"} {
		wg.Add(1)
		go func(raw string) {
			defer wg.Done()
			_ = lim.Wait(context.Background(), raw)
		}(u)
	}
	wg.Wait()
	if time.Since(diffStart) > 30*time.Millisecond {
		t.Fatalf("expected distinct hosts to proceed immediately, took %v", time.Since(diffStart))
	}

	// Context cancellation should abort waiting immediately.
	_ = lim.Wait(context.Background(), "https://slow.test/1")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := lim.Wait(ctx, "https://slow.test/2"); err == nil {
		t.Fatalf("expected cancelled context error")
	}
}

type flakyHTTPClient struct {
	mu    sync.Mutex
	calls int
}

func (f *flakyHTTPClient) Get(_ context.Context, rawURL string, _ map[string]string, _ map[string]string) (*HTTPResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.calls == 1 {
		return &HTTPResponse{StatusCode: 503, FinalURL: rawURL}, nil
	}
	return &HTTPResponse{StatusCode: 200, Body: []byte("ok"), FinalURL: rawURL}, nil
}

func (f *flakyHTTPClient) PostForm(_ context.Context, rawURL string, _ map[string]string, _ map[string]string, _ map[string]string) (*HTTPResponse, error) {
	return &HTTPResponse{StatusCode: 200, FinalURL: rawURL}, nil
}

func (f *flakyHTTPClient) PostJSON(_ context.Context, rawURL string, _ any, _ map[string]string, _ map[string]string) (*HTTPResponse, error) {
	return &HTTPResponse{StatusCode: 200, FinalURL: rawURL}, nil
}

func TestRateLimitedClientRetries503AndBreakerTrips(t *testing.T) {
	// Verify breaker ignores ErrNotFound and trips on consecutive ErrBlocked.
	br := NewSiteBreaker(2, 60*time.Millisecond)
	if tripped := br.RecordFailure("javdb", ErrNotFound); tripped {
		t.Fatalf("ErrNotFound must not trip breaker")
	}
	if ok, _ := br.Allow("javdb"); !ok {
		t.Fatalf("expected javdb allowed after ErrNotFound")
	}
	br.RecordFailure("javdb", ErrBlocked)
	if tripped := br.RecordFailure("javdb", ErrBlocked); !tripped {
		t.Fatalf("expected second ErrBlocked to trip breaker")
	}
	if ok, _ := br.Allow("javdb"); ok {
		t.Fatalf("expected javdb blocked while circuit is open")
	}
	time.Sleep(70 * time.Millisecond)
	if ok, _ := br.Allow("javdb"); !ok {
		t.Fatalf("expected javdb allowed again after cooldown")
	}

	// Verify GET retries once after 503.
	flaky := &flakyHTTPClient{}
	lim := NewHostLimiter(5 * time.Millisecond)
	client := WrapWithRateLimit(flaky, lim)
	// Override penalty check by ensuring retry completes with 200.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	resp, err := client.Get(ctx, "https://retry.test/a", nil, nil)
	if err != nil || resp.StatusCode != 200 || flaky.calls != 2 {
		t.Fatalf("expected retry to succeed on 2nd call: calls=%d status=%v err=%v", flaky.calls, resp, err)
	}
}
