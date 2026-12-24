package upstream

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

type Config struct {
	BaseURL       string
	Scenario      string
	Timeout       time.Duration
	StreamTimeout time.Duration
	IdleTimeout   time.Duration
	HeaderTimeout time.Duration
	DialTimeout   time.Duration
	MaxBodyBytes  int
	MaxEventBytes int
}

type OpenAI struct {
	bailian   bool
	cfg       Config
	http      *http.Client
	authorize func(*http.Request)
}

// NewMock 只用于受信任的本地启动配置。外部网关使用 NewGateway。
func NewMock(c Config) (*OpenAI, error) {
	if c.BaseURL == "" {
		c.BaseURL = "http://127.0.0.1:9090"
	}
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.Scheme != "http" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.String() != c.BaseURL {
		return nil, &Error{Kind: Configuration}
	}
	port, err := strconv.ParseUint(u.Port(), 10, 16)
	if err != nil || port == 0 || (!net.ParseIP(u.Hostname()).IsLoopback() && u.Host != "mock:9090") {
		return nil, &Error{Kind: Configuration}
	}
	switch c.Scenario {
	case "", "normal", "slow", "timeout", "unauthorized", "rate_limit", "server_error", "invalid_json", "missing_choices", "missing_usage", "broken_sse", "missing_done", "disconnect":
	default:
		return nil, &Error{Kind: Configuration}
	}
	return newClient(c)
}

func newClient(c Config) (*OpenAI, error) {
	for p, d := range map[*time.Duration]time.Duration{
		&c.Timeout:       30 * time.Second,
		&c.StreamTimeout: 120 * time.Second,
		&c.IdleTimeout:   30 * time.Second,
		&c.HeaderTimeout: 15 * time.Second,
		&c.DialTimeout:   5 * time.Second,
	} {
		if *p < 0 {
			return nil, &Error{Kind: Configuration}
		}
		if *p == 0 {
			*p = d
		}
	}
	if c.MaxBodyBytes == 0 {
		c.MaxBodyBytes = 2 << 20
	}
	if c.MaxEventBytes == 0 {
		c.MaxEventBytes = 256 << 10
	}
	if c.MaxBodyBytes < 1 || c.MaxBodyBytes > 64<<20 || c.MaxEventBytes < 1 || c.MaxEventBytes > 8<<20 {
		return nil, &Error{Kind: Configuration}
	}
	transport := &http.Transport{
		DialContext:            (&net.Dialer{Timeout: c.DialTimeout, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:    5 * time.Second,
		ResponseHeaderTimeout:  c.HeaderTimeout,
		IdleConnTimeout:        90 * time.Second,
		MaxIdleConns:           32,
		MaxIdleConnsPerHost:    16,
		MaxConnsPerHost:        32,
		MaxResponseHeaderBytes: 64 << 10,
	}
	return &OpenAI{cfg: c, http: &http.Client{
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

func (c *OpenAI) CloseIdleConnections() { c.http.CloseIdleConnections() }

type consume func(context.Context, io.Reader, *Metrics) error

func (c *OpenAI) do(ctx context.Context, path string, body []byte, stream bool, read consume) (m Metrics, err error) {
	timeout, media := c.cfg.Timeout, "application/json"
	if stream {
		timeout, media = c.cfg.StreamTimeout, "text/event-stream"
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	method := http.MethodGet
	if body != nil {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.BaseURL+path, bytes.NewReader(body))
	if err != nil {
		return Metrics{ErrorType: Configuration}, &Error{Kind: Configuration}
	}
	req.Header.Set("Accept", media)
	if c.authorize != nil {
		c.authorize(req)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		if c.cfg.Scenario != "" {
			req.Header.Set("X-Mock-Scenario", c.cfg.Scenario)
		}
	}

	m.StartedAt = time.Now()
	defer func() {
		m.Duration = time.Since(m.StartedAt).Milliseconds()
		m.Success = err == nil
		if err != nil {
			m.ErrorType = classify(ctx, err)
			err = fmt.Errorf("%s %s: %w", method, path, &Error{Kind: m.ErrorType, Status: m.Status})
		}
	}()
	res, err := c.http.Do(req)
	if err != nil {
		return m, err
	}
	defer res.Body.Close()
	m.Status = res.StatusCode
	if m.Status != 200 {
		return m, &Error{Kind: statusKind(m.Status)}
	}
	contentType, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if contentType != media {
		return m, &Error{Kind: Protocol}
	}
	var reader io.Reader = res.Body
	if stream {
		reader = &idleReader{body: res.Body, idle: c.cfg.IdleTimeout, cancel: stop}
	}
	err = read(ctx, reader, &m)
	return m, err
}

func (c *OpenAI) decode(r io.Reader, dst any) error {
	b, err := io.ReadAll(io.LimitReader(r, int64(c.cfg.MaxBodyBytes)+1))
	if err != nil {
		return err
	}
	if len(b) > c.cfg.MaxBodyBytes {
		return &Error{Kind: Protocol}
	}
	if err = json.Unmarshal(b, dst); err != nil {
		if !json.Valid(b) {
			return &Error{Kind: InvalidJSON}
		}
		return &Error{Kind: Protocol}
	}
	return nil
}
