package httpx

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"

	"mdl/internal/core"
)

// ByteRange is the byte interval requested by a Stream call.
type ByteRange = core.ByteRange

const maxNonMediaBody = 64 << 20

// Config configures a Client. Sleep and Random are injectable for tests.
type Config struct {
	UserAgent          string
	Headers            map[string]string
	MaxRetries         int
	Timeout            time.Duration
	Proxy              string
	NoCheckCertificate bool
	SourceAddress      string
	ForceIPv4          bool
	ForceIPv6          bool
	CookieJar          http.CookieJar
	SleepRequests      time.Duration
	Sleep              func(context.Context, time.Duration) error
	Random             func() float64
}

// Response is a fully buffered non-media response.
type Response struct {
	StatusCode int
	Header     http.Header
	Body       []byte
	FinalURL   string
}

// ReqOpt customizes a single HTTP request.
type ReqOpt func(*requestOptions)

type requestOptions struct {
	headers   map[string]string
	query     url.Values
	timeout   time.Duration
	retryPost bool
	noCache   bool
}

// WithHeader adds one header to a request.
func WithHeader(key, value string) ReqOpt {
	return func(o *requestOptions) { o.headers[key] = value }
}

// WithHeaders adds several headers to a request.
func WithHeaders(headers map[string]string) ReqOpt {
	return func(o *requestOptions) {
		for k, v := range headers {
			o.headers[k] = v
		}
	}
}

// WithReferer sets the Referer header.
func WithReferer(u string) ReqOpt {
	return func(o *requestOptions) { o.headers["Referer"] = u }
}

// WithQuery appends query parameters to the request URL.
func WithQuery(query url.Values) ReqOpt {
	return func(o *requestOptions) { o.query = query }
}

// WithTimeout overrides the default timeout for one request.
func WithTimeout(d time.Duration) ReqOpt {
	return func(o *requestOptions) { o.timeout = d }
}

// WithNoCache adds a cache-busting query parameter.
func WithNoCache() ReqOpt {
	return func(o *requestOptions) { o.noCache = true }
}

// WithRetryPost allows retrying a POST request.
func WithRetryPost() ReqOpt {
	return func(o *requestOptions) { o.retryPost = true }
}

// Client is the shared HTTP client with cookies, retries, and default headers.
type Client struct {
	hc          *http.Client
	cfg         Config
	sleep       func(context.Context, time.Duration) error
	random      func() float64
	mu          sync.Mutex
	lastRequest time.Time
}

// New constructs a Client from cfg. It never performs network I/O.
func New(cfg Config) (*Client, error) {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 30 * time.Second
	}
	if cfg.MaxRetries < 0 {
		return nil, fmt.Errorf("negative retry count %d", cfg.MaxRetries)
	}
	network := "tcp"
	switch {
	case cfg.ForceIPv4:
		network = "tcp4"
	case cfg.ForceIPv6:
		network = "tcp6"
	}
	var localAddr net.Addr
	if cfg.SourceAddress != "" {
		ip := net.ParseIP(cfg.SourceAddress)
		if ip == nil {
			return nil, fmt.Errorf("invalid source address %q", cfg.SourceAddress)
		}
		localAddr = &net.TCPAddr{IP: ip}
	}
	dialer := &net.Dialer{Timeout: cfg.Timeout, KeepAlive: 30 * time.Second, LocalAddr: localAddr}
	transport := &http.Transport{
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          64,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, addr)
		},
		TLSClientConfig: &tls.Config{InsecureSkipVerify: cfg.NoCheckCertificate}, //nolint:gosec // explicit opt-in flag
	}
	if cfg.Proxy != "" {
		proxyURL, err := url.Parse(cfg.Proxy)
		if err != nil {
			return nil, fmt.Errorf("invalid proxy %q: %w", cfg.Proxy, err)
		}
		transport.Proxy = http.ProxyURL(proxyURL)
	}
	jar := cfg.CookieJar
	if jar == nil {
		var err error
		jar, err = cookiejar.New(nil)
		if err != nil {
			return nil, fmt.Errorf("create cookie jar: %w", err)
		}
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = "Mozilla/5.0 (compatible; mdl/1.0)"
	}
	hc := &http.Client{Transport: transport, Timeout: cfg.Timeout, Jar: jar}
	hc.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return fmt.Errorf("stopped after 10 redirects")
		}
		if len(via) > 0 && req.URL.Host != via[0].URL.Host {
			req.Header.Del("Authorization")
		}
		return nil
	}
	sleep, random := cfg.Sleep, cfg.Random
	if sleep == nil {
		sleep = defaultSleep
	}
	if random == nil {
		random = defaultRandom
	}
	return &Client{hc: hc, cfg: cfg, sleep: sleep, random: random}, nil
}

func (c *Client) newRequest(ctx context.Context, method, rawURL string, opts *requestOptions) (*http.Request, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("parse URL %q: %w", rawURL, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("unsupported scheme %q in %q", u.Scheme, rawURL)
	}
	if opts.query != nil {
		q := u.Query()
		for k, values := range opts.query {
			for _, v := range values {
				q.Add(k, v)
			}
		}
		u.RawQuery = q.Encode()
	}
	if opts.noCache {
		q := u.Query()
		q.Set("_mdl", fmt.Sprintf("%d", c.lastRequest.UnixNano()))
		u.RawQuery = q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	for k, v := range c.cfg.Headers {
		req.Header.Set(k, v)
	}
	for k, v := range opts.headers {
		req.Header.Set(k, v)
	}
	return req, nil
}

// Do executes a request with retries and returns the final HTTP response.
// Callers must close resp.Body.
func (c *Client) Do(ctx context.Context, method, rawURL string, body io.Reader, ro ...ReqOpt) (*http.Response, error) {
	opts := &requestOptions{headers: make(map[string]string)}
	for _, apply := range ro {
		apply(opts)
	}
	if opts.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, opts.timeout)
		defer cancel()
	}
	var lastErr error
	for attempt := 0; attempt <= c.cfg.MaxRetries; attempt++ {
		req, err := c.newRequest(ctx, method, rawURL, opts)
		if err != nil {
			return nil, err
		}
		if body != nil {
			req.Body = io.NopCloser(body)
		}
		c.mu.Lock()
		wait := time.Duration(0)
		if c.cfg.SleepRequests > 0 && !c.lastRequest.IsZero() {
			wait = c.cfg.SleepRequests - time.Since(c.lastRequest)
		}
		c.lastRequest = time.Now()
		c.mu.Unlock()
		if wait > 0 {
			if err := c.sleep(ctx, wait); err != nil {
				return nil, err
			}
		}
		resp, err := c.hc.Do(req)
		if err == nil && (resp.StatusCode < 500 || !shouldRetry(resp.StatusCode)) {
			return resp, nil
		}
		if err == nil && shouldRetry(resp.StatusCode) && attempt < c.cfg.MaxRetries {
			delay, ok := retryAfter(resp)
			if !ok {
				delay = backoff(attempt, 500*time.Millisecond, 30*time.Second, c.random)
			}
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
			resp.Body.Close()
			if waitErr := c.sleep(ctx, delay); waitErr != nil {
				return nil, waitErr
			}
			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
			continue
		}
		if err == nil {
			return resp, nil
		}
		lastErr = err
		if method != http.MethodGet && method != http.MethodHead && !opts.retryPost {
			return nil, fmt.Errorf("%s %s: %w", method, Redact(rawURL), err)
		}
		if attempt < c.cfg.MaxRetries {
			delay := backoff(attempt, 500*time.Millisecond, 30*time.Second, c.random)
			if waitErr := c.sleep(ctx, delay); waitErr != nil {
				return nil, waitErr
			}
		}
	}
	return nil, fmt.Errorf("%s %s after %d retries: %w", method, Redact(rawURL), c.cfg.MaxRetries+1, lastErr)
}

// Get performs a GET request. The caller must close the response body.
func (c *Client) Get(ctx context.Context, rawURL string, ro ...ReqOpt) (*http.Response, error) {
	return c.Do(ctx, http.MethodGet, rawURL, nil, ro...)
}

// Head performs a HEAD request. The caller must close the response body.
func (c *Client) Head(ctx context.Context, rawURL string, ro ...ReqOpt) (*http.Response, error) {
	return c.Do(ctx, http.MethodHead, rawURL, nil, ro...)
}

// Post performs a POST request with body. The caller must close the response body.
func (c *Client) Post(ctx context.Context, rawURL string, body io.Reader, ro ...ReqOpt) (*http.Response, error) {
	return c.Do(ctx, http.MethodPost, rawURL, body, ro...)
}

func (c *Client) read(ctx context.Context, rawURL string, ro ...ReqOpt) (*Response, error) {
	resp, err := c.Get(ctx, rawURL, ro...)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxNonMediaBody))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", Redact(rawURL), err)
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("GET %s: HTTP %d", Redact(rawURL), resp.StatusCode)
	}
	return &Response{StatusCode: resp.StatusCode, Header: resp.Header, Body: data, FinalURL: resp.Request.URL.String()}, nil
}

// GetString fetches rawURL and returns its body as a string.
func (c *Client) GetString(ctx context.Context, rawURL string, ro ...ReqOpt) (string, error) {
	resp, err := c.read(ctx, rawURL, ro...)
	if err != nil {
		return "", err
	}
	return string(resp.Body), nil
}

// GetJSON fetches rawURL and decodes its JSON body into out.
func (c *Client) GetJSON(ctx context.Context, rawURL string, out any, ro ...ReqOpt) error {
	resp, err := c.read(ctx, rawURL, ro...)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(resp.Body, out); err != nil {
		return fmt.Errorf("decode JSON from %s: %w", Redact(rawURL), err)
	}
	return nil
}

// GetDoc fetches rawURL and parses the HTML body.
func (c *Client) GetDoc(ctx context.Context, rawURL string, ro ...ReqOpt) (*goquery.Document, error) {
	resp, err := c.read(ctx, rawURL, ro...)
	if err != nil {
		return nil, err
	}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(resp.Body))
	if err != nil {
		return nil, fmt.Errorf("parse HTML from %s: %w", Redact(rawURL), err)
	}
	return doc, nil
}

// ResolveRedirect follows redirects and returns the final URL.
func (c *Client) ResolveRedirect(ctx context.Context, rawURL string) (string, error) {
	resp, err := c.Get(ctx, rawURL)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	return resp.Request.URL.String(), nil
}

// Stream opens a media response without buffering it. When rng is non-nil it
// sends a Range header; callers must close the returned body.
func (c *Client) Stream(ctx context.Context, rawURL string, rng *ByteRange, ro ...ReqOpt) (*http.Response, error) {
	if rng != nil {
		end := rng.Offset + rng.Length - 1
		if rng.Length <= 0 {
			end = 0
		}
		ro = append(ro, WithHeader("Range", fmt.Sprintf("bytes=%d-%d", rng.Offset, end)))
	}
	resp, err := c.Get(ctx, rawURL, ro...)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		resp.Body.Close()
		return nil, fmt.Errorf("GET %s: HTTP %d", Redact(rawURL), resp.StatusCode)
	}
	return resp, nil
}

// Redact removes query values from a URL before it is logged.
func Redact(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.RawQuery == "" {
		return rawURL
	}
	query := u.Query()
	for key := range query {
		query.Set(key, "REDACTED")
	}
	u.RawQuery = query.Encode()
	return u.String()
}

// IsHTTPError reports whether err carries an HTTP status of status.
func IsHTTPError(err error, status int) bool {
	return err != nil && strings.Contains(err.Error(), fmt.Sprintf("HTTP %d", status))
}
