package scraper

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	DefaultHostInterval    = 350 * time.Millisecond
	DefaultBreakerFailures = 3
	DefaultBreakerCooldown = 3 * time.Minute
)

// HostLimiter enforces a minimum interval between consecutive requests to the same host,
// while allowing requests to different hosts to proceed concurrently.
type HostLimiter struct {
	interval time.Duration
	mu       sync.Mutex
	nextAt   map[string]time.Time
}

func NewHostLimiter(interval time.Duration) *HostLimiter {
	if interval <= 0 {
		interval = DefaultHostInterval
	}
	return &HostLimiter{
		interval: interval,
		nextAt:   make(map[string]time.Time),
	}
}

// Wait blocks until the caller's slot for rawURL's host arrives or ctx is cancelled.
func (l *HostLimiter) Wait(ctx context.Context, rawURL string) error {
	if l == nil || l.interval <= 0 {
		return nil
	}
	host := extractHostKey(rawURL)
	if host == "" {
		return nil
	}

	l.mu.Lock()
	now := time.Now()
	slot := l.nextAt[host]
	if slot.Before(now) {
		slot = now
	}
	l.nextAt[host] = slot.Add(l.interval)
	waitDur := time.Until(slot)
	l.mu.Unlock()

	if waitDur <= 0 {
		return nil
	}
	timer := time.NewTimer(waitDur)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// Penalize pushes the host's next available slot forward by backoff (e.g. after HTTP 429/503).
func (l *HostLimiter) Penalize(rawURL string, backoff time.Duration) {
	if l == nil || backoff <= 0 {
		return
	}
	host := extractHostKey(rawURL)
	if host == "" {
		return
	}
	l.mu.Lock()
	target := time.Now().Add(backoff)
	if target.After(l.nextAt[host]) {
		l.nextAt[host] = target
	}
	l.mu.Unlock()
}

func retryBackoff(headers http.Header, fallback time.Duration) time.Duration {
	if headers != nil {
		if ra := strings.TrimSpace(headers.Get("Retry-After")); ra != "" {
			if secs, err := strconv.Atoi(ra); err == nil && secs > 0 {
				d := time.Duration(secs) * time.Second
				if d > 10*time.Second {
					return 10 * time.Second
				}
				return d
			}
		}
	}
	return fallback
}

func isRetryableStatus(code int) bool {
	return code == http.StatusTooManyRequests ||
		code == http.StatusBadGateway ||
		code == http.StatusServiceUnavailable ||
		code == http.StatusGatewayTimeout
}

func extractHostKey(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

type rateLimitedClient struct {
	base    HTTPClient
	limiter *HostLimiter
}

// WrapWithRateLimit wraps an HTTPClient with a shared per-host rate limiter.
func WrapWithRateLimit(base HTTPClient, limiter *HostLimiter) HTTPClient {
	if base == nil || limiter == nil {
		return base
	}
	return &rateLimitedClient{base: base, limiter: limiter}
}

func (c *rateLimitedClient) Get(ctx context.Context, rawURL string, headers map[string]string, cookies map[string]string) (*HTTPResponse, error) {
	const maxAttempts = 2
	var lastResp *HTTPResponse
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if err := c.limiter.Wait(ctx, rawURL); err != nil {
			return nil, err
		}
		resp, err := c.base.Get(ctx, rawURL, headers, cookies)
		if err == nil && resp != nil && !isRetryableStatus(resp.StatusCode) {
			return resp, nil
		}
		lastResp, lastErr = resp, err
		if attempt+1 >= maxAttempts || ctx.Err() != nil {
			break
		}
		backoff := 1500 * time.Millisecond
		if resp != nil {
			backoff = retryBackoff(resp.Headers, 2*time.Second)
		}
		c.limiter.Penalize(rawURL, backoff)
	}
	return lastResp, lastErr
}

func (c *rateLimitedClient) PostForm(ctx context.Context, rawURL string, data map[string]string, headers map[string]string, cookies map[string]string) (*HTTPResponse, error) {
	if err := c.limiter.Wait(ctx, rawURL); err != nil {
		return nil, err
	}
	return c.base.PostForm(ctx, rawURL, data, headers, cookies)
}

func (c *rateLimitedClient) PostJSON(ctx context.Context, rawURL string, payload any, headers map[string]string, cookies map[string]string) (*HTTPResponse, error) {
	if err := c.limiter.Wait(ctx, rawURL); err != nil {
		return nil, err
	}
	return c.base.PostJSON(ctx, rawURL, payload, headers, cookies)
}

// ClientPool caches HTTPClient instances keyed by (proxyURL, timeoutSeconds)
// so TLS/Keep-Alive connections and per-host rate limits are shared across tasks.
type ClientPool struct {
	factory func(proxyURL string, timeoutSeconds int) (HTTPClient, error)
	limiter *HostLimiter

	mu      sync.Mutex
	clients map[string]HTTPClient
}

func NewClientPool(factory func(proxyURL string, timeoutSeconds int) (HTTPClient, error), limiter *HostLimiter) *ClientPool {
	if factory == nil {
		factory = NewTLSClient
	}
	return &ClientPool{
		factory: factory,
		limiter: limiter,
		clients: make(map[string]HTTPClient),
	}
}

func (p *ClientPool) Get(proxyURL string, timeoutSeconds int) (HTTPClient, error) {
	if timeoutSeconds <= 0 {
		timeoutSeconds = 30
	}
	key := fmt.Sprintf("%s|%d", strings.TrimSpace(proxyURL), timeoutSeconds)

	p.mu.Lock()
	defer p.mu.Unlock()
	if c, ok := p.clients[key]; ok {
		return c, nil
	}
	base, err := p.factory(proxyURL, timeoutSeconds)
	if err != nil {
		return nil, err
	}
	wrapped := WrapWithRateLimit(base, p.limiter)
	p.clients[key] = wrapped
	return wrapped, nil
}

// SiteBreaker tracks consecutive blocking/network failures per site and temporarily
// cools down unhealthy sites so batch scrapes do not stall repeatedly on dead mirrors.
type SiteBreaker struct {
	threshold int
	cooldown  time.Duration

	mu     sync.Mutex
	states map[string]*breakerState
}

type breakerState struct {
	failures  int
	openUntil time.Time
}

func NewSiteBreaker(threshold int, cooldown time.Duration) *SiteBreaker {
	if threshold <= 0 {
		threshold = DefaultBreakerFailures
	}
	if cooldown <= 0 {
		cooldown = DefaultBreakerCooldown
	}
	return &SiteBreaker{
		threshold: threshold,
		cooldown:  cooldown,
		states:    make(map[string]*breakerState),
	}
}

func (b *SiteBreaker) Allow(site string) (bool, time.Duration) {
	if b == nil {
		return true, 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	st, ok := b.states[site]
	if !ok || st.openUntil.IsZero() {
		return true, 0
	}
	rem := time.Until(st.openUntil)
	if rem <= 0 {
		st.openUntil = time.Time{}
		st.failures = 0
		return true, 0
	}
	return false, rem
}

func (b *SiteBreaker) RecordSuccess(site string) {
	if b == nil {
		return
	}
	b.mu.Lock()
	delete(b.states, site)
	b.mu.Unlock()
}

// RecordFailure records a site error; benign misses (ErrNotFound / ErrLoginRequired)
// and caller cancellations do not trip the breaker.
func (b *SiteBreaker) RecordFailure(site string, err error) bool {
	if b == nil || err == nil {
		return false
	}
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrLoginRequired) || errors.Is(err, context.Canceled) {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	st, ok := b.states[site]
	if !ok {
		st = &breakerState{}
		b.states[site] = st
	}
	st.failures++
	if st.failures >= b.threshold {
		st.openUntil = time.Now().Add(b.cooldown)
		return true
	}
	return false
}
